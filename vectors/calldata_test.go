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

// exactOutFixture covers both exact-output shapes in one file: a single-pool
// SWAP_EXACT_OUT_SINGLE swap and the two-hop SWAP_EXACT_OUT route, each under
// UR 2.0 and 2.1.1. Exact output is a separate builder because the path names
// the input side of each hop and the settle amount is a maximum, not a known
// input.
type exactOutFixture struct {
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
		ZeroForOne      bool   `json:"zeroForOne"`
		AmountOut       string `json:"amountOut"`
		AmountInMaximum string `json:"amountInMaximum"`
		HookData        string `json:"hookData"`
	} `json:"swap"`
	Plan         string `json:"plan"`
	Calldata     string `json:"calldata"`
	PlanV211     string `json:"planV211"`
	CalldataV211 string `json:"calldataV211"`
	Route        struct {
		Pools []struct {
			Currency0    string `json:"currency0"`
			Currency1    string `json:"currency1"`
			Fee          uint32 `json:"fee"`
			TickSpacing  int32  `json:"tickSpacing"`
			Hooks        string `json:"hooks"`
			SqrtRatioX96 string `json:"sqrtRatioX96"`
			Liquidity    string `json:"liquidity"`
			TickCurrent  int    `json:"tickCurrent"`
		} `json:"pools"`
		Input           string   `json:"input"`
		Output          string   `json:"output"`
		AmountOut       string   `json:"amountOut"`
		AmountInMaximum string   `json:"amountInMaximum"`
		Plan            string   `json:"plan"`
		Calldata        string   `json:"calldata"`
		MinHopPriceX36  []string `json:"minHopPriceX36"`
		PlanV211        string   `json:"planV211"`
		CalldataV211    string   `json:"calldataV211"`
	} `json:"route"`
	Value string `json:"value"`
}

func TestExactOutCalldataVectors(t *testing.T) {
	b, err := os.ReadFile("../testdata/exact_out_calldata.json")
	if err != nil {
		t.Fatalf("read exact-out calldata (run scripts/gencalldata.sh): %v", err)
	}
	var f exactOutFixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("parse exact-out calldata: %v", err)
	}

	// Single pool.
	usdc, err := entities.NewToken(1, f.Pool.Currency0, "USDC", "USD Coin", 6)
	if err != nil {
		t.Fatal(err)
	}
	weth, err := entities.NewToken(1, f.Pool.Currency1, "WETH", "Wrapped Ether", 18)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := entities.NewPool(usdc, weth, f.Pool.Fee, f.Pool.TickSpacing, f.Pool.Hooks,
		mustBig(t, f.Pool.SqrtRatioX96), mustBig(t, f.Pool.Liquidity), f.Pool.TickCurrent)
	if err != nil {
		t.Fatal(err)
	}
	checkExactOut(t, "single", func(version planner.URVersion) (string, string, string, error) {
		mp, plan, err := uniswapv4sdk.BuildSwapExactOut(uniswapv4sdk.SwapExactOut{
			Pool:            pool,
			ZeroForOne:      f.Swap.ZeroForOne,
			AmountOut:       mustBig(t, f.Swap.AmountOut),
			AmountInMaximum: mustBig(t, f.Swap.AmountInMaximum),
			RouterVersion:   version,
		})
		return planHex(plan), mp.Calldata, mp.Value, err
	}, f.Plan, f.Calldata, f.PlanV211, f.CalldataV211, f.Value)

	// Two-hop route.
	pools := make([]*entities.Pool, len(f.Route.Pools))
	for i, p := range f.Route.Pools {
		pool, err := entities.NewPool(
			routeCurrency(p.Currency0), routeCurrency(p.Currency1),
			p.Fee, p.TickSpacing, p.Hooks,
			mustBig(t, p.SqrtRatioX96), mustBig(t, p.Liquidity), p.TickCurrent,
		)
		if err != nil {
			t.Fatalf("pool %d: %v", i, err)
		}
		pools[i] = pool
	}
	minHop := make([]*big.Int, len(f.Route.MinHopPriceX36))
	for i, v := range f.Route.MinHopPriceX36 {
		minHop[i] = mustBig(t, v)
	}
	checkExactOut(t, "route", func(version planner.URVersion) (string, string, string, error) {
		r := uniswapv4sdk.RouteExactOut{
			Pools:           pools,
			Input:           routeCurrency(f.Route.Input),
			AmountOut:       mustBig(t, f.Route.AmountOut),
			AmountInMaximum: mustBig(t, f.Route.AmountInMaximum),
			RouterVersion:   version,
		}
		if version == planner.V2_1_1 {
			r.MinHopPriceX36 = minHop
		}
		mp, plan, err := uniswapv4sdk.BuildRouteSwapExactOut(r)
		return planHex(plan), mp.Calldata, mp.Value, err
	}, f.Route.Plan, f.Route.Calldata, f.Route.PlanV211, f.Route.CalldataV211, f.Value)
}

// exactOutRoute3Fixture is the three-hop exact-output route emitted by
// scripts/gencalldata.js. It pins the path direction past the point where two
// hops can still come out right by accident: with three pools of different
// fee, tick spacing and hooks, the order the reference walks is unambiguous.
type exactOutRoute3Fixture struct {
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
	Swap struct {
		Input           string `json:"input"`
		Output          string `json:"output"`
		AmountOut       string `json:"amountOut"`
		AmountInMaximum string `json:"amountInMaximum"`
	} `json:"swap"`
	Plan           string   `json:"plan"`
	Calldata       string   `json:"calldata"`
	MinHopPriceX36 []string `json:"minHopPriceX36"`
	PlanV211       string   `json:"planV211"`
	CalldataV211   string   `json:"calldataV211"`
	Value          string   `json:"value"`
}

func TestExactOutRoute3Vectors(t *testing.T) {
	b, err := os.ReadFile("../testdata/exact_out_route3.json")
	if err != nil {
		t.Fatalf("read three-hop exact-out calldata (run scripts/gencalldata.sh): %v", err)
	}
	var f exactOutRoute3Fixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("parse three-hop exact-out calldata: %v", err)
	}

	pools := make([]*entities.Pool, len(f.Pools))
	for i, p := range f.Pools {
		pool, err := entities.NewPool(
			routeCurrency(p.Currency0), routeCurrency(p.Currency1),
			p.Fee, p.TickSpacing, p.Hooks,
			mustBig(t, p.SqrtRatioX96), mustBig(t, p.Liquidity), p.TickCurrent,
		)
		if err != nil {
			t.Fatalf("pool %d: %v", i, err)
		}
		pools[i] = pool
	}
	minHop := make([]*big.Int, len(f.MinHopPriceX36))
	for i, v := range f.MinHopPriceX36 {
		minHop[i] = mustBig(t, v)
	}

	checkExactOut(t, "route (3 hops)", func(version planner.URVersion) (string, string, string, error) {
		r := uniswapv4sdk.RouteExactOut{
			Pools:           pools,
			Input:           routeCurrency(f.Swap.Input),
			AmountOut:       mustBig(t, f.Swap.AmountOut),
			AmountInMaximum: mustBig(t, f.Swap.AmountInMaximum),
			RouterVersion:   version,
		}
		if version == planner.V2_1_1 {
			r.MinHopPriceX36 = minHop
		}
		mp, plan, err := uniswapv4sdk.BuildRouteSwapExactOut(r)
		return planHex(plan), mp.Calldata, mp.Value, err
	}, f.Plan, f.Calldata, f.PlanV211, f.CalldataV211, f.Value)
}

// checkExactOut runs one builder under both router versions and compares plan,
// calldata and value against the fixture.
func checkExactOut(t *testing.T, name string,
	build func(planner.URVersion) (planHex, calldata, value string, err error),
	plan, calldata, planV211, calldataV211, value string,
) {
	t.Helper()
	for _, c := range []struct {
		version        planner.URVersion
		plan, calldata string
	}{
		{planner.V2_0, plan, calldata},
		{planner.V2_1_1, planV211, calldataV211},
	} {
		gotPlan, gotCalldata, gotValue, err := build(c.version)
		if err != nil {
			t.Fatalf("%s %s: %v", name, c.version, err)
		}
		if gotPlan != c.plan {
			t.Errorf("%s %s plan mismatch\n got %s\nwant %s", name, c.version, gotPlan, c.plan)
		}
		if gotCalldata != c.calldata {
			t.Errorf("%s %s calldata mismatch\n got %s\nwant %s", name, c.version, gotCalldata, c.calldata)
		}
		if gotValue != value {
			t.Errorf("%s %s value got %s want %s", name, c.version, gotValue, value)
		}
	}
}

func mustBig(t *testing.T, s string) *big.Int {
	t.Helper()
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		t.Fatalf("bad integer %q", s)
	}
	return n
}

func planHex(p *planner.Plan) string {
	if p == nil {
		return ""
	}
	return p.EncodeHex()
}

// routeCurrency builds a currency from an address; decimals do not reach the
// encoding, and the zero address is native ETH.
func routeCurrency(addr string) entities.Currency {
	if strings.EqualFold(addr, entities.AddressZero) {
		return entities.Ether
	}
	return entities.MustToken(1, addr, "T", "Token", 18)
}
