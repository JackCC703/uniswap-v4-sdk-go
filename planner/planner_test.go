package planner_test

import (
	"math/big"
	"testing"

	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
	"github.com/JackCC703/uniswap-v4-sdk-go/planner"
	"github.com/JackCC703/uniswap-v4-sdk-go/router"
)

var (
	usdc = entities.MustToken(1, "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", "USDC", "USD Coin", 6)
	weth = entities.MustToken(1, "0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2", "WETH", "Wrapped Ether", 18)
)

func TestPoolKeyOrdersNativeFirst(t *testing.T) {
	key, err := entities.NewPoolKey(weth, entities.Ether, 500, 10, entities.AddressZero)
	if err != nil {
		t.Fatal(err)
	}
	if key.Currency0 != entities.AddressZero {
		t.Fatalf("native currency must sort first, got %s", key.Currency0)
	}
	if key.Currency1 != weth.Address() {
		t.Fatalf("token must sort second, got %s", key.Currency1)
	}
}

func TestPoolKeyOrdersByAddress(t *testing.T) {
	key, err := entities.NewPoolKey(weth, usdc, 500, 10, entities.AddressZero)
	if err != nil {
		t.Fatal(err)
	}
	// USDC (0xa0..) sorts before WETH (0xc0..)
	if key.Currency0 != usdc.Address() || key.Currency1 != weth.Address() {
		t.Fatalf("expected USDC first, got %s / %s", key.Currency0, key.Currency1)
	}
}

func TestHookPermissionsDecode(t *testing.T) {
	// bits 7 (beforeSwap) and 11 (beforeAddLiquidity) set
	perms, err := entities.Permissions("0x0000000000000000000000000000000000000800")
	if err != nil {
		t.Fatal(err)
	}
	if !perms.BeforeAddLiquidity || perms.BeforeSwap {
		t.Fatalf("unexpected decode: %+v", perms)
	}
	if got := perms.PermissionBits().Uint64(); got != 0x800 {
		t.Fatalf("round trip failed: %#x", got)
	}
}

func TestPlanEncodesActionsAndParams(t *testing.T) {
	key, err := entities.NewPoolKey(usdc, weth, 500, 10, entities.AddressZero)
	if err != nil {
		t.Fatal(err)
	}
	p := planner.NewPlan(planner.V2_0)
	if err := p.AddSwapExactInSingle(planner.SwapExactInSingleParams{
		PoolKey:          key,
		ZeroForOne:       true,
		AmountIn:         big.NewInt(1000000),
		AmountOutMinimum: big.NewInt(0),
		HookData:         nil,
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.AddSettleAll(mustBig("0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48"), big.NewInt(1000000)); err != nil {
		t.Fatal(err)
	}
	if err := p.AddTakeAll(mustBig("0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2"), big.NewInt(0)); err != nil {
		t.Fatal(err)
	}

	actions := p.ActionsHex()
	if actions != "0x060c0f" {
		t.Fatalf("unexpected actions %s", actions)
	}
	// abi.encode(bytes,bytes[]): two heads then tails -> 128 bytes of head
	if n := len(p.Encode()); n <= 128 {
		t.Fatalf("encoding suspiciously short: %d", n)
	}
	if len(p.ParamsHex()) != 3 {
		t.Fatalf("expected 3 params, got %d", len(p.ParamsHex()))
	}
}

func TestRouterExecuteEnvelope(t *testing.T) {
	key, err := entities.NewPoolKey(usdc, weth, 500, 10, entities.AddressZero)
	if err != nil {
		t.Fatal(err)
	}
	p := planner.NewPlan(planner.V2_0)
	if err := p.AddSwapExactInSingle(planner.SwapExactInSingleParams{
		PoolKey:          key,
		ZeroForOne:       true,
		AmountIn:         big.NewInt(1),
		AmountOutMinimum: big.NewInt(0),
	}); err != nil {
		t.Fatal(err)
	}
	rp := router.NewRoutePlanner()
	if err := rp.AddV4Swap(p); err != nil {
		t.Fatal(err)
	}
	if got := rp.CommandsHex(); got != "0x10" {
		t.Fatalf("unexpected commands %s", got)
	}
	params, err := rp.Execute(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "0x" + hexBytes(router.ExecuteNoDeadlineSelector())
	if params.Calldata[:10] != want {
		t.Fatalf("unexpected selector %s, want %s", params.Calldata[:10], want)
	}
	withDeadline, err := rp.Execute(big.NewInt(1700000000))
	if err != nil {
		t.Fatal(err)
	}
	if withDeadline.Calldata[:10] != "0x"+hexBytes(router.ExecuteSelector()) {
		t.Fatalf("unexpected deadline selector %s", withDeadline.Calldata[:10])
	}
}

func mustBig(s string) string { return s }

func hexBytes(b []byte) string {
	const d = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, x := range b {
		out = append(out, d[x>>4], d[x&0xf])
	}
	return string(out)
}
