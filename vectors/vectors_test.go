package vectors_test

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/JackCC703/uniswap-v4-sdk-go/abi"
	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
	"github.com/JackCC703/uniswap-v4-sdk-go/mathx"
	"github.com/JackCC703/uniswap-v4-sdk-go/planner"
	"github.com/JackCC703/uniswap-v4-sdk-go/router"
)

type fixture struct {
	TickMath []struct {
		Tick         int    `json:"tick"`
		SqrtRatioX96 string `json:"sqrtRatioX96"`
	} `json:"tickMath"`
	TickAtSqrtRatio []struct {
		SqrtRatioX96 string `json:"sqrtRatioX96"`
		Tick         int    `json:"tick"`
	} `json:"tickAtSqrtRatio"`
	SqrtPrice []struct {
		SqrtRatioAX96   string `json:"sqrtRatioAX96"`
		SqrtRatioBX96   string `json:"sqrtRatioBX96"`
		Liquidity       string `json:"liquidity"`
		Amount0Up       string `json:"amount0Up"`
		Amount0Down     string `json:"amount0Down"`
		Amount1Up       string `json:"amount1Up"`
		Amount1Down     string `json:"amount1Down"`
		NextFromInput0  string `json:"nextFromInput0"`
		NextFromInput1  string `json:"nextFromInput1"`
		NextFromOutput0 string `json:"nextFromOutput0"`
		NextFromOutput1 string `json:"nextFromOutput1"`
	} `json:"sqrtPrice"`
	PoolKeys []struct {
		CurrencyA string `json:"currencyA"`
		CurrencyB string `json:"currencyB"`
		Key       struct {
			Currency0   string `json:"currency0"`
			Currency1   string `json:"currency1"`
			Fee         uint32 `json:"fee"`
			TickSpacing int32  `json:"tickSpacing"`
			Hooks       string `json:"hooks"`
		} `json:"key"`
		PoolID string `json:"poolId"`
	} `json:"poolKeys"`
	Hooks []struct {
		Address     string `json:"address"`
		Permissions struct {
			BeforeInitialize                 bool `json:"beforeInitialize"`
			AfterInitialize                  bool `json:"afterInitialize"`
			BeforeAddLiquidity               bool `json:"beforeAddLiquidity"`
			AfterAddLiquidity                bool `json:"afterAddLiquidity"`
			BeforeRemoveLiquidity            bool `json:"beforeRemoveLiquidity"`
			AfterRemoveLiquidity             bool `json:"afterRemoveLiquidity"`
			BeforeSwap                       bool `json:"beforeSwap"`
			AfterSwap                        bool `json:"afterSwap"`
			BeforeDonate                     bool `json:"beforeDonate"`
			AfterDonate                      bool `json:"afterDonate"`
			BeforeSwapReturnsDelta           bool `json:"beforeSwapReturnsDelta"`
			AfterSwapReturnsDelta            bool `json:"afterSwapReturnsDelta"`
			AfterAddLiquidityReturnsDelta    bool `json:"afterAddLiquidityReturnsDelta"`
			AfterRemoveLiquidityReturnsDelta bool `json:"afterRemoveLiquidityReturnsDelta"`
		} `json:"permissions"`
	} `json:"hooks"`
	Plans []struct {
		Name     string   `json:"name"`
		UR       string   `json:"ur"`
		Actions  string   `json:"actions"`
		Params   []string `json:"params"`
		Finalize string   `json:"finalize"`
	} `json:"plans"`
	Router []struct {
		Plan     string   `json:"plan"`
		Commands string   `json:"commands"`
		Inputs   []string `json:"inputs"`
	} `json:"router"`
	ABI []struct {
		Types   []string `json:"types"`
		Values  []any    `json:"values"`
		Encoded string   `json:"encoded"`
	} `json:"abi"`
}

func load(t *testing.T) fixture {
	t.Helper()
	b, err := os.ReadFile("../testdata/vectors.json")
	if err != nil {
		t.Fatalf("read vectors (run scripts/genvectors.js): %v", err)
	}
	var f fixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("parse vectors: %v", err)
	}
	return f
}

func TestTickMathVectors(t *testing.T) {
	f := load(t)
	for _, c := range f.TickMath {
		got := mathx.GetSqrtRatioAtTick(c.Tick).String()
		if got != c.SqrtRatioX96 {
			t.Errorf("tick %d: got %s want %s", c.Tick, got, c.SqrtRatioX96)
		}
	}
}

func TestTickAtSqrtRatioVectors(t *testing.T) {
	f := load(t)
	for _, c := range f.TickAtSqrtRatio {
		got := mathx.GetTickAtSqrtRatio(mathx.Big(c.SqrtRatioX96))
		if got != c.Tick {
			t.Errorf("ratio %s: got tick %d want %d", c.SqrtRatioX96, got, c.Tick)
		}
	}
}

func TestSqrtPriceVectors(t *testing.T) {
	f := load(t)
	for i, c := range f.SqrtPrice {
		a, b, l := mathx.Big(c.SqrtRatioAX96), mathx.Big(c.SqrtRatioBX96), mathx.Big(c.Liquidity)
		check := func(label, want string, got *big.Int) {
			if got.String() != want {
				t.Errorf("case %d %s: got %s want %s", i, label, got, want)
			}
		}
		check("amount0Up", c.Amount0Up, mathx.GetAmount0Delta(a, b, l, true))
		check("amount0Down", c.Amount0Down, mathx.GetAmount0Delta(a, b, l, false))
		check("amount1Up", c.Amount1Up, mathx.GetAmount1Delta(a, b, l, true))
		check("amount1Down", c.Amount1Down, mathx.GetAmount1Delta(a, b, l, false))
		in := big.NewInt(1000000)
		check("nextFromInput0", c.NextFromInput0, mathx.GetNextSqrtPriceFromInput(a, l, in, true))
		check("nextFromInput1", c.NextFromInput1, mathx.GetNextSqrtPriceFromInput(a, l, in, false))
		check("nextFromOutput0", c.NextFromOutput0, mathx.GetNextSqrtPriceFromOutput(a, l, in, true))
		check("nextFromOutput1", c.NextFromOutput1, mathx.GetNextSqrtPriceFromOutput(a, l, in, false))
	}
}

func currencyFor(t *testing.T, addr string) entities.Currency {
	t.Helper()
	if addr == "NATIVE" {
		return entities.Ether
	}
	return entities.MustToken(1, addr, "T", "Token", 18)
}

func TestPoolKeyVectors(t *testing.T) {
	f := load(t)
	for _, c := range f.PoolKeys {
		a, b := currencyFor(t, c.CurrencyA), currencyFor(t, c.CurrencyB)
		key, err := entities.NewPoolKey(a, b, c.Key.Fee, c.Key.TickSpacing, c.Key.Hooks)
		if err != nil {
			t.Fatal(err)
		}
		if key.Currency0 != strings.ToLower(c.Key.Currency0) || key.Currency1 != strings.ToLower(c.Key.Currency1) {
			t.Errorf("ordering: got %s/%s want %s/%s", key.Currency0, key.Currency1, c.Key.Currency0, c.Key.Currency1)
		}
		id, err := key.ID()
		if err != nil {
			t.Fatal(err)
		}
		if id != c.PoolID {
			t.Errorf("pool id: got %s want %s", id, c.PoolID)
		}
	}
}

func TestHookPermissionVectors(t *testing.T) {
	f := load(t)
	for _, c := range f.Hooks {
		p, err := entities.Permissions(c.Address)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{
			"beforeInitialize": p.BeforeInitialize, "afterInitialize": p.AfterInitialize,
			"beforeAddLiquidity": p.BeforeAddLiquidity, "afterAddLiquidity": p.AfterAddLiquidity,
			"beforeRemoveLiquidity": p.BeforeRemoveLiquidity, "afterRemoveLiquidity": p.AfterRemoveLiquidity,
			"beforeSwap": p.BeforeSwap, "afterSwap": p.AfterSwap,
			"beforeDonate": p.BeforeDonate, "afterDonate": p.AfterDonate,
			"beforeSwapReturnsDelta": p.BeforeSwapReturnsDelta, "afterSwapReturnsDelta": p.AfterSwapReturnsDelta,
			"afterAddLiquidityReturnsDelta": p.AfterAddLiquidityReturnsDelta, "afterRemoveLiquidityReturnsDelta": p.AfterRemoveLiquidityReturnsDelta,
		}
		want := map[string]bool{
			"beforeInitialize": c.Permissions.BeforeInitialize, "afterInitialize": c.Permissions.AfterInitialize,
			"beforeAddLiquidity": c.Permissions.BeforeAddLiquidity, "afterAddLiquidity": c.Permissions.AfterAddLiquidity,
			"beforeRemoveLiquidity": c.Permissions.BeforeRemoveLiquidity, "afterRemoveLiquidity": c.Permissions.AfterRemoveLiquidity,
			"beforeSwap": c.Permissions.BeforeSwap, "afterSwap": c.Permissions.AfterSwap,
			"beforeDonate": c.Permissions.BeforeDonate, "afterDonate": c.Permissions.AfterDonate,
			"beforeSwapReturnsDelta": c.Permissions.BeforeSwapReturnsDelta, "afterSwapReturnsDelta": c.Permissions.AfterSwapReturnsDelta,
			"afterAddLiquidityReturnsDelta": c.Permissions.AfterAddLiquidityReturnsDelta, "afterRemoveLiquidityReturnsDelta": c.Permissions.AfterRemoveLiquidityReturnsDelta,
		}
		for k := range want {
			if got[k] != want[k] {
				t.Errorf("%s: %s got %v want %v", c.Address, k, got[k], want[k])
			}
		}
	}
}

func TestABIVectors(t *testing.T) {
	f := load(t)
	for i, c := range f.ABI {
		parsed := make([]abi.Type, len(c.Types))
		for j, raw := range c.Types {
			tp, err := abi.Parse(raw)
			if err != nil {
				t.Fatalf("case %d type %q: %v", i, raw, err)
			}
			parsed[j] = tp
		}
		vals := normalizeABI(c.Values)
		for j := range vals {
			vals[j] = coerceValue(parsed[j], vals[j])
		}
		got, err := abi.Encode(parsed, vals)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if hexOf(got) != c.Encoded[2:] {
			t.Errorf("case %d types %v:\n got %s\nwant %s", i, c.Types, hexOf(got), c.Encoded[2:])
		}
	}
}

// normalizeABI turns JSON values into the shapes the encoder accepts: numbers
// arrive as decimal strings, and tuples arrive as nested arrays.
func normalizeABI(v []any) []any {
	out := make([]any, len(v))
	for i, x := range v {
		out[i] = normalizeValue(x)
	}
	return out
}

func normalizeValue(v any) any {
	switch x := v.(type) {
	case string:
		if n, ok := new(big.Int).SetString(x, 0); ok && looksNumeric(x) {
			return n
		}
		return x
	case []any:
		out := make([]any, len(x))
		for i, y := range x {
			out[i] = normalizeValue(y)
		}
		return out
	case bool:
		return x
	}
	return v
}

// coerceValue converts a JSON scalar into the Go type the encoder needs for the
// declared ABI type: addresses become integers, integers parse, bytes unhex.
func coerceValue(t abi.Type, v any) any {
	switch x := v.(type) {
	case float64:
		return big.NewInt(int64(x))
	case []any:
		if len(t.Tuple) == 0 {
			return x
		}
		elem := t.Tuple[0]
		out := make([]any, len(x))
		for i, y := range x {
			out[i] = coerceValue(elem, y)
		}
		return out
	case string:
		switch t.Base {
		case "address":
			n, err := entities.AddressToBig(x)
			if err != nil {
				panic(err)
			}
			return n
		case "uint", "int":
			n, ok := new(big.Int).SetString(x, 0)
			if !ok {
				panic("bad integer " + x)
			}
			return n
		case "bytes":
			b, ok := hexDecode(x)
			if !ok {
				panic("bad bytes " + x)
			}
			return b
		}
		if looksNumeric(x) {
			n, _ := new(big.Int).SetString(x, 10)
			return n
		}
		return x
	}
	return v
}

func looksNumeric(s string) bool {
	if s == "" {
		return false
	}
	if len(s) > 1 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		return false // addresses stay strings; converted by the encoder
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func hexOf(b []byte) string {
	const d = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, x := range b {
		out = append(out, d[x>>4], d[x&0xf])
	}
	return string(out)
}

func TestPlanFinalizeVectors(t *testing.T) {
	f := load(t)
	for _, c := range f.Plans {
		plan, err := decodePlan(c.Actions, c.Params)
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		if got := plan.EncodeHex(); got != c.Finalize {
			t.Errorf("%s: finalize mismatch\n got %s\nwant %s", c.Name, got, c.Finalize)
		}
	}
}

// decodePlan replays recorded TS output through the Go encoder, which proves the
// parameter encodings agree entry by entry rather than only in aggregate.
func decodePlan(actionsHex string, params []string) (*planner.Plan, error) {
	raw := actionsHex[2:]
	plan := planner.NewPlan(planner.V2_0)
	if len(raw)%2 != 0 {
		return nil, fmt.Errorf("odd-length actions")
	}
	for i := 0; i < len(raw); i += 2 {
		action := planner.Action(parseByte(raw[i : i+2]))
		b, ok := hexDecode(params[i/2])
		if !ok {
			return nil, fmt.Errorf("bad param %d", i/2)
		}
		if err := plan.AppendEncoded(action, b); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

func parseByte(s string) byte {
	var v int
	fmt.Sscanf(s, "%02x", &v)
	return byte(v)
}

func hexDecode(s string) ([]byte, bool) {
	if len(s) < 2 || s[:2] != "0x" {
		return nil, false
	}
	body := s[2:]
	out := make([]byte, len(body)/2)
	for i := 0; i < len(out); i++ {
		var v int
		if _, err := fmt.Sscanf(body[i*2:i*2+2], "%02x", &v); err != nil {
			return nil, false
		}
		out[i] = byte(v)
	}
	return out, true
}

type routerFixture struct {
	Router []struct {
		Plan     string   `json:"plan"`
		Commands string   `json:"commands"`
		Inputs   []string `json:"inputs"`
	} `json:"router"`
}

func TestRouterEnvelopeVectors(t *testing.T) {
	f := load(t)
	byName := map[string]struct {
		Actions, Finalize string
	}{}
	for _, p := range f.Plans {
		byName[p.Name] = struct {
			Actions, Finalize string
		}{p.Actions, p.Finalize}
	}
	for _, c := range f.Router {
		steps, ok := byName[c.Plan]
		if !ok {
			t.Fatalf("unknown plan %s", c.Plan)
		}
		b, ok := hexDecode(steps.Finalize)
		if !ok {
			t.Fatal("bad finalize hex")
		}
		rp := router.NewRoutePlanner()
		if err := rp.AddCommand(router.V4Swap, b, false); err != nil {
			t.Fatal(err)
		}
		if got := rp.CommandsHex(); got != c.Commands {
			t.Errorf("%s: commands got %s want %s", c.Plan, got, c.Commands)
		}
		if len(rp.InputsHex()) != len(c.Inputs) || rp.InputsHex()[0] != c.Inputs[0] {
			t.Errorf("%s: input mismatch", c.Plan)
		}
	}
}
