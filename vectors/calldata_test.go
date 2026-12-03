package vectors_test

import (
	"encoding/json"
	"math/big"
	"os"
	"strings"
	"testing"

	uniswapv4sdk "github.com/JackCC703/uniswap-v4-sdk-go"
	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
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
