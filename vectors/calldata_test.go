package vectors_test

import (
	"encoding/json"
	"math/big"
	"os"
	"strings"
	"testing"

	uniswapv4sdk "github.com/JackCC703/uniswap-v4-sdk-go"
	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
	"github.com/JackCC703/uniswap-v4-sdk-go/planner"
)

// calldataFixture is the end-to-end request produced by the TypeScript SDKs, as
// emitted by scripts/gencalldata.js. Unlike the plan vectors, it pins the whole
// path a caller submits: pool key, swap intent, actions, V4_SWAP command and the
// execute() envelope.
//
// It exists because the plan vectors replay TS-encoded parameters back through
// the Go encoder, which cannot catch a mistake the reference made once and both
// sides then agreed on. This fixture is the reference's output checked byte for
// byte against a swap the Go SDK builds from scratch.
type calldataFixture struct {
	Source string `json:"source"`
	Pool   struct {
		Currency0    string `json:"currency0"`
		Currency1    string `json:"currency1"`
		Fee          uint32 `json:"fee"`
		TickSpacing  int32  `json:"tickSpacing"`
		Hooks        string `json:"hooks"`
		SqrtRatioX96 string `json:"sqrtRatioX96"`
		Liquidity    string `json:"liquidity"`
		TickCurrent  int    `json:"tickCurrent"`
	} `json:"pool"`
	Swap struct {
		ZeroForOne   bool   `json:"zeroForOne"`
		AmountIn     string `json:"amountIn"`
		AmountOutMin string `json:"amountOutMin"`
		HookData     string `json:"hookData"`
	} `json:"swap"`
	Plan     string `json:"plan"`
	Calldata string `json:"calldata"`
	Value    string `json:"value"`
}

func TestSwapCalldataVectors(t *testing.T) {
	b, err := os.ReadFile("../testdata/swap_calldata.json")
	if err != nil {
		t.Fatalf("read swap calldata (run scripts/gencalldata.sh): %v", err)
	}
	var f calldataFixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("parse swap calldata: %v", err)
	}

	usdc, err := entities.NewToken(1, f.Pool.Currency0, "USDC", "USD Coin", 6)
	if err != nil {
		t.Fatal(err)
	}
	weth, err := entities.NewToken(1, f.Pool.Currency1, "WETH", "Wrapped Ether", 18)
	if err != nil {
		t.Fatal(err)
	}
	sqrt, ok := new(big.Int).SetString(f.Pool.SqrtRatioX96, 10)
	if !ok {
		t.Fatalf("bad sqrtRatioX96 %q", f.Pool.SqrtRatioX96)
	}
	liq, ok := new(big.Int).SetString(f.Pool.Liquidity, 10)
	if !ok {
		t.Fatalf("bad liquidity %q", f.Pool.Liquidity)
	}
	pool, err := entities.NewPool(usdc, weth, f.Pool.Fee, f.Pool.TickSpacing, f.Pool.Hooks, sqrt, liq, f.Pool.TickCurrent)
	if err != nil {
		t.Fatal(err)
	}
	key := pool.Key()
	if !strings.EqualFold(key.Currency0, f.Pool.Currency0) || !strings.EqualFold(key.Currency1, f.Pool.Currency1) {
		t.Fatalf("pool sorted as %s/%s, fixture is %s/%s", key.Currency0, key.Currency1, f.Pool.Currency0, f.Pool.Currency1)
	}

	amountIn, ok := new(big.Int).SetString(f.Swap.AmountIn, 10)
	if !ok {
		t.Fatalf("bad amountIn %q", f.Swap.AmountIn)
	}
	amountOutMin, ok := new(big.Int).SetString(f.Swap.AmountOutMin, 10)
	if !ok {
		t.Fatalf("bad amountOutMin %q", f.Swap.AmountOutMin)
	}

	mp, plan, err := uniswapv4sdk.BuildSwap(uniswapv4sdk.Swap{
		Pool:         pool,
		ZeroForOne:   f.Swap.ZeroForOne,
		AmountIn:     amountIn,
		AmountOutMin: amountOutMin,
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := plan.EncodeHex(); got != f.Plan {
		t.Errorf("plan mismatch\n got %s\nwant %s", got, f.Plan)
	}
	if mp.Calldata != f.Calldata {
		t.Errorf("calldata mismatch\n got %s\nwant %s", mp.Calldata, f.Calldata)
	}
	if mp.Value != f.Value {
		t.Errorf("value got %s want %s", mp.Value, f.Value)
	}
}

// routeFixture is the same idea for a multi-hop route: two pools, SWAP_EXACT_IN
// with a PathKey array instead of SWAP_EXACT_IN_SINGLE.
type routeFixture struct {
	Source string `json:"source"`
	Pools  []struct {
		Currency0    string `json:"currency0"`
		Currency1    string `json:"currency1"`
		Fee          uint32 `json:"fee"`
		TickSpacing  int32  `json:"tickSpacing"`
		Hooks        string `json:"hooks"`
		SqrtRatioX96 string `json:"sqrtRatioX96"`
		Liquidity    string `json:"liquidity"`
		TickCurrent  int    `json:"tickCurrent"`
	} `json:"pools"`
	Route struct {
		Input        string `json:"input"`
		AmountIn     string `json:"amountIn"`
		AmountOutMin string `json:"amountOutMin"`
	} `json:"route"`
	Plan     string `json:"plan"`
	Calldata string `json:"calldata"`
	// The same route under UR 2.1.1, whose swap struct adds minHopPriceX36.
	MinHopPriceX36 []string `json:"minHopPriceX36"`
	PlanV211       string   `json:"planV211"`
	CalldataV211   string   `json:"calldataV211"`
	Value          string   `json:"value"`
}

func TestRouteCalldataVectors(t *testing.T) {
	b, err := os.ReadFile("../testdata/route_calldata.json")
	if err != nil {
		t.Fatalf("read route calldata (run scripts/gencalldata.sh): %v", err)
	}
	var f routeFixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("parse route calldata: %v", err)
	}

	pools := make([]*entities.Pool, len(f.Pools))
	for i, p := range f.Pools {
		sqrt, ok := new(big.Int).SetString(p.SqrtRatioX96, 10)
		if !ok {
			t.Fatalf("pool %d: bad sqrtRatioX96 %q", i, p.SqrtRatioX96)
		}
		liq, ok := new(big.Int).SetString(p.Liquidity, 10)
		if !ok {
			t.Fatalf("pool %d: bad liquidity %q", i, p.Liquidity)
		}
		pool, err := entities.NewPool(
			routeCurrency(p.Currency0), routeCurrency(p.Currency1),
			p.Fee, p.TickSpacing, p.Hooks, sqrt, liq, p.TickCurrent,
		)
		if err != nil {
			t.Fatalf("pool %d: %v", i, err)
		}
		pools[i] = pool
	}

	amountIn, ok := new(big.Int).SetString(f.Route.AmountIn, 10)
	if !ok {
		t.Fatalf("bad amountIn %q", f.Route.AmountIn)
	}
	amountOutMin, ok := new(big.Int).SetString(f.Route.AmountOutMin, 10)
	if !ok {
		t.Fatalf("bad amountOutMin %q", f.Route.AmountOutMin)
	}

	mp, plan, err := uniswapv4sdk.BuildRouteSwap(uniswapv4sdk.Route{
		Pools:        pools,
		Input:        routeCurrency(f.Route.Input),
		AmountIn:     amountIn,
		AmountOutMin: amountOutMin,
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := plan.EncodeHex(); got != f.Plan {
		t.Errorf("plan mismatch\n got %s\nwant %s", got, f.Plan)
	}
	if mp.Calldata != f.Calldata {
		t.Errorf("calldata mismatch\n got %s\nwant %s", mp.Calldata, f.Calldata)
	}
	if mp.Value != f.Value {
		t.Errorf("value got %s want %s", mp.Value, f.Value)
	}

	if f.PlanV211 == "" {
		return
	}
	minHop := make([]*big.Int, len(f.MinHopPriceX36))
	for i, v := range f.MinHopPriceX36 {
		n, ok := new(big.Int).SetString(v, 10)
		if !ok {
			t.Fatalf("bad minHopPriceX36[%d] %q", i, v)
		}
		minHop[i] = n
	}
	mp, plan, err = uniswapv4sdk.BuildRouteSwap(uniswapv4sdk.Route{
		Pools:          pools,
		Input:          routeCurrency(f.Route.Input),
		AmountIn:       amountIn,
		AmountOutMin:   amountOutMin,
		MinHopPriceX36: minHop,
		RouterVersion:  planner.V2_1_1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.EncodeHex(); got != f.PlanV211 {
		t.Errorf("2.1.1 plan mismatch\n got %s\nwant %s", got, f.PlanV211)
	}
	if mp.Calldata != f.CalldataV211 {
		t.Errorf("2.1.1 calldata mismatch\n got %s\nwant %s", mp.Calldata, f.CalldataV211)
	}
}

// routeCurrency builds a currency from an address; decimals do not reach the
// encoding, and the zero address is native ETH.
func routeCurrency(addr string) entities.Currency {
	if strings.EqualFold(addr, entities.AddressZero) {
		return entities.Ether
	}
	return entities.MustToken(1, addr, "T", "Token", 18)
}
