// Package quoter asks Uniswap v4's V4Quoter what a swap would return, over
// JSON-RPC eth_call.
//
// V4Quoter performs the swap inside a PoolManager lock and reports the result;
// the call is not view, but eth_call discards the simulated state, so no
// transaction is sent and no funds are needed. Use it against the block you
// intend to trade at.
//
//	c := quoter.NewClient("https://eth.llamarpc.com")
//	q, err := c.QuoteExactInSingle(ctx, pool.Key(), true, big.NewInt(100_000_000), nil)
package quoter

import (
	"context"
	"fmt"
	"math/big"
	"net/http"

	"golang.org/x/crypto/sha3"

	"github.com/JackCC703/uniswap-v4-sdk-go/abi"
	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
	"github.com/JackCC703/uniswap-v4-sdk-go/internal/ethrpc"
	"github.com/JackCC703/uniswap-v4-sdk-go/planner"
)

// MainnetV4Quoter is the V4Quoter deployed beside the mainnet PoolManager.
const MainnetV4Quoter = "0x99bd42b2b22e531f283b7f8a86dff631eb16a9d1"

const (
	sigExactInSingle = "quoteExactInputSingle(((address,address,uint24,int24,address),bool,uint128,bytes))"
	sigExactIn       = "quoteExactInput((address,(address,uint24,int24,address,bytes)[],uint128))"
)

// Quote is one simulated swap.
type Quote struct {
	// AmountOut is the output amount the swap would produce, in the output
	// currency's base units.
	AmountOut *big.Int
	// GasEstimate is the quoter's estimate for executing the swap.
	GasEstimate uint64
}

// Client quotes through one V4Quoter contract.
type Client struct {
	rpc    *ethrpc.Client
	quoter string
}

// NewClient returns a client that talks to rpcURL and quotes through the
// mainnet V4Quoter.
func NewClient(rpcURL string) *Client {
	return NewClientAt(rpcURL, MainnetV4Quoter)
}

// NewClientAt is NewClient for another chain's V4Quoter deployment.
func NewClientAt(rpcURL, quoter string) *Client {
	return NewClientWithHTTP(rpcURL, quoter, nil)
}

// NewClientWithHTTP is NewClientAt with a caller-supplied HTTP client, for a
// proxy or a custom transport. A nil client means a default one with a 30s
// timeout.
func NewClientWithHTTP(rpcURL, quoter string, hc *http.Client) *Client {
	return &Client{rpc: ethrpc.New(rpcURL, hc), quoter: quoter}
}

// QuoteExactInSingle quotes an exact-input swap in one pool. hookData is what
// the pool's hooks receive; nil for pools without hooks.
func (c *Client) QuoteExactInSingle(ctx context.Context, key entities.PoolKey, zeroForOne bool, amountIn *big.Int, hookData []byte) (Quote, error) {
	if amountIn == nil || amountIn.Sign() <= 0 {
		return Quote{}, fmt.Errorf("quoter: amountIn must be positive")
	}
	return c.quote(ctx, sigExactInSingle,
		"((address,address,uint24,int24,address),bool,uint128,bytes)",
		[]any{key.Tuple(), zeroForOne, amountIn, hookData},
	)
}

// QuoteExactIn quotes an exact-input swap along a path. The keys are the same
// ones an exact-input swap encodes: one per pool, naming the currency that hop
// produces. The quoter reports one aggregate output, not per-hop amounts.
func (c *Client) QuoteExactIn(ctx context.Context, exactCurrency entities.Currency, path []planner.PathKey, amountIn *big.Int) (Quote, error) {
	if exactCurrency == nil {
		return Quote{}, fmt.Errorf("quoter: input currency is required")
	}
	if len(path) == 0 {
		return Quote{}, fmt.Errorf("quoter: path needs at least one key")
	}
	if amountIn == nil || amountIn.Sign() <= 0 {
		return Quote{}, fmt.Errorf("quoter: amountIn must be positive")
	}
	in, err := addressOf(exactCurrency)
	if err != nil {
		return Quote{}, err
	}
	keys, err := pathValues(path)
	if err != nil {
		return Quote{}, err
	}
	return c.quote(ctx, sigExactIn,
		"(address,(address,uint24,int24,address,bytes)[],uint128)",
		[]any{in, keys, amountIn},
	)
}

func (c *Client) quote(ctx context.Context, signature, tupleType string, members []any) (Quote, error) {
	args, err := abi.EncodeString([]string{tupleType}, []any{members})
	if err != nil {
		return Quote{}, fmt.Errorf("quoter: encode %s: %w", signature, err)
	}
	data := append(selector(signature), args...)
	out, err := c.rpc.Call(ctx, c.quoter, data)
	if err != nil {
		return Quote{}, fmt.Errorf("quoter: %s: %w", signature, err)
	}
	if len(out) < 64 {
		return Quote{}, fmt.Errorf("quoter: %s: short return data: %d bytes", signature, len(out))
	}
	return Quote{
		AmountOut:   new(big.Int).SetBytes(out[:32]),
		GasEstimate: new(big.Int).SetBytes(out[32:64]).Uint64(),
	}, nil
}

// pathValues builds the ABI tuples for a PathKey array.
func pathValues(path []planner.PathKey) ([]any, error) {
	out := make([]any, len(path))
	for i, k := range path {
		currency, err := addressOf(k.IntermediateCurrency)
		if err != nil {
			return nil, fmt.Errorf("quoter: path key %d: %w", i, err)
		}
		hooks, err := addressOf(k.Hooks)
		if err != nil {
			return nil, fmt.Errorf("quoter: path key %d hooks: %w", i, err)
		}
		out[i] = []any{
			currency,
			new(big.Int).SetUint64(uint64(k.Fee)),
			big.NewInt(int64(k.TickSpacing)),
			hooks,
			k.HookData,
		}
	}
	return out, nil
}

// addressOf normalises a currency or hook address to what the encoder takes.
func addressOf(a any) (*big.Int, error) {
	var s string
	switch v := a.(type) {
	case entities.Currency:
		if v.IsNative() {
			s = entities.AddressZero
		} else {
			s = v.Address()
		}
	case string:
		s = v
	default:
		return nil, fmt.Errorf("quoter: %T is not an address", a)
	}
	normalized, err := entities.NormalizeAddress(s)
	if err != nil {
		return nil, fmt.Errorf("quoter: %w", err)
	}
	n, err := entities.AddressToBig(normalized)
	if err != nil {
		return nil, fmt.Errorf("quoter: address %q: %w", s, err)
	}
	return n, nil
}

func selector(signature string) []byte {
	h := sha3.NewLegacyKeccak256()
	h.Write([]byte(signature))
	return h.Sum(nil)[:4]
}
