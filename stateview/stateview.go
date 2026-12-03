// Package stateview reads Uniswap v4 pool state through the StateView lens
// contract over JSON-RPC eth_call.
//
// StateView does not simulate swaps; it exposes what the singleton
// PoolManager already stores — slot0, liquidity, fees and tick state — for a
// given PoolId. Those reads are what a quote starts from: pool price and
// liquidity at the block being traded against, without trusting a snapshot.
// The swap simulation itself belongs to V4Quoter or local math.
//
// The client speaks plain JSON-RPC, so the caller supplies their own endpoint:
//
//	c := stateview.NewClient("https://eth.llamarpc.com")
//	pool, err := c.LoadPool(ctx, usdc, weth, 500, 10, entities.AddressZero)
package stateview

import (
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"strings"

	"golang.org/x/crypto/sha3"

	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
	"github.com/JackCC703/uniswap-v4-sdk-go/internal/ethrpc"
)

// MainnetStateView is the StateView deployed beside the mainnet PoolManager.
const MainnetStateView = "0x7ffe42c4a5deea5b0fec41c94c136cf115597227"

// Client reads pool state through one StateView contract.
type Client struct {
	rpc       *ethrpc.Client
	stateView string
}

// NewClient returns a client that talks to rpcURL and reads through the
// mainnet StateView.
func NewClient(rpcURL string) *Client {
	return NewClientAt(rpcURL, MainnetStateView)
}

// NewClientAt is NewClient for another chain's StateView deployment.
func NewClientAt(rpcURL, stateView string) *Client {
	return NewClientWithHTTP(rpcURL, stateView, nil)
}

// NewClientWithHTTP is NewClientAt with a caller-supplied HTTP client, for a
// proxy or a custom transport. A nil client means a default one with a 30s
// timeout.
func NewClientWithHTTP(rpcURL, stateView string, hc *http.Client) *Client {
	return &Client{rpc: ethrpc.New(rpcURL, hc), stateView: stateView}
}

// Slot0 is the price and fee state of a pool.
type Slot0 struct {
	// SqrtPriceX96 is the current price as a Q64.96 square root.
	SqrtPriceX96 *big.Int
	// Tick is the current tick.
	Tick int32
	// ProtocolFee packs the two protocol fee shares; zero when the pool pays
	// none.
	ProtocolFee uint32
	// LPFee is the pool's fee, in hundredths of a bip (500 = 0.05%).
	LPFee uint32
}

// Slot0 reads the pool's price, tick and fee state.
func (c *Client) Slot0(ctx context.Context, poolID string) (Slot0, error) {
	data, err := c.call(ctx, "getSlot0(bytes32)", poolID)
	if err != nil {
		return Slot0{}, err
	}
	sqrt, err := word(data, 0)
	if err != nil {
		return Slot0{}, err
	}
	tick, err := word(data, 1)
	if err != nil {
		return Slot0{}, err
	}
	protocolFee, err := word(data, 2)
	if err != nil {
		return Slot0{}, err
	}
	lpFee, err := word(data, 3)
	if err != nil {
		return Slot0{}, err
	}
	return Slot0{
		SqrtPriceX96: sqrt,
		Tick:         int32(signed(tick).Int64()),
		ProtocolFee:  uint32(protocolFee.Uint64()),
		LPFee:        uint32(lpFee.Uint64()),
	}, nil
}

// Liquidity reads the pool's current in-range liquidity.
func (c *Client) Liquidity(ctx context.Context, poolID string) (*big.Int, error) {
	data, err := c.call(ctx, "getLiquidity(bytes32)", poolID)
	if err != nil {
		return nil, err
	}
	return word(data, 0)
}

// ProtocolFees reads the fees accrued to the protocol, per currency.
func (c *Client) ProtocolFees(ctx context.Context, poolID string) (amount0, amount1 *big.Int, err error) {
	data, err := c.call(ctx, "getProtocolFees(bytes32)", poolID)
	if err != nil {
		return nil, nil, err
	}
	amount0, err = word(data, 0)
	if err != nil {
		return nil, nil, err
	}
	amount1, err = word(data, 1)
	return amount0, amount1, err
}

// FeeGrowthGlobals reads the pool-wide fee growth accumulators, X128.
func (c *Client) FeeGrowthGlobals(ctx context.Context, poolID string) (feeGrowth0, feeGrowth1 *big.Int, err error) {
	data, err := c.call(ctx, "getFeeGrowthGlobals(bytes32)", poolID)
	if err != nil {
		return nil, nil, err
	}
	feeGrowth0, err = word(data, 0)
	if err != nil {
		return nil, nil, err
	}
	feeGrowth1, err = word(data, 1)
	return feeGrowth0, feeGrowth1, err
}

// LoadPool reads a pool's slot0 and liquidity and returns it as an
// entities.Pool, ready to build calldata against. It reads at the RPC's latest
// block taken separately for the two calls; use Slot0 and Liquidity directly
// when both must come from the same block.
func (c *Client) LoadPool(ctx context.Context, a, b entities.Currency, fee uint32, tickSpacing int32, hooks string) (*entities.Pool, error) {
	key, err := entities.NewPoolKey(a, b, fee, tickSpacing, hooks)
	if err != nil {
		return nil, err
	}
	id, err := key.ID()
	if err != nil {
		return nil, err
	}
	slot, err := c.Slot0(ctx, id)
	if err != nil {
		return nil, err
	}
	liquidity, err := c.Liquidity(ctx, id)
	if err != nil {
		return nil, err
	}
	return entities.NewPool(a, b, fee, tickSpacing, hooks, slot.SqrtPriceX96, liquidity, int(slot.Tick))
}

// call encodes a function call with one bytes32 argument and returns the
// raw return data.
func (c *Client) call(ctx context.Context, signature, poolID string) ([]byte, error) {
	id, err := poolIDArg(poolID)
	if err != nil {
		return nil, err
	}
	out, err := c.rpc.Call(ctx, c.stateView, append(selector(signature), id...))
	if err != nil {
		return nil, fmt.Errorf("stateview: %s: %w", signature, err)
	}
	return out, nil
}

// poolIDArg converts a 0x-prefixed 32-byte PoolId to its ABI argument bytes.
func poolIDArg(poolID string) ([]byte, error) {
	s := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(poolID)), "0x")
	if len(s) != 64 {
		return nil, fmt.Errorf("stateview: pool id %q is not 32 bytes", poolID)
	}
	id, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("stateview: pool id %q: %w", poolID, err)
	}
	return id, nil
}

// word returns the i-th 32-byte word of return data.
func word(data []byte, i int) (*big.Int, error) {
	if len(data) < 32*(i+1) {
		return nil, fmt.Errorf("stateview: short return data: %d bytes, want at least %d", len(data), 32*(i+1))
	}
	return new(big.Int).SetBytes(data[32*i : 32*(i+1)]), nil
}

// signed reinterprets an ABI int256 word as a two's-complement integer.
func signed(w *big.Int) *big.Int {
	if w.Bit(255) == 0 {
		return w
	}
	two256 := new(big.Int).Lsh(big.NewInt(1), 256)
	return new(big.Int).Sub(w, two256)
}

func selector(signature string) []byte {
	h := sha3.NewLegacyKeccak256()
	h.Write([]byte(signature))
	return h.Sum(nil)[:4]
}
