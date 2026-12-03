package uniswapv4sdk_test

import (
	"math/big"
	"testing"

	uniswapv4sdk "github.com/JackCC703/uniswap-v4-sdk-go"
	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
	"github.com/JackCC703/uniswap-v4-sdk-go/mathx"
	"github.com/JackCC703/uniswap-v4-sdk-go/router"
)

func hex(b []byte) string {
	const d = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, x := range b {
		out = append(out, d[x>>4], d[x&0xf])
	}
	return string(out)
}

func TestBuildSwapShape(t *testing.T) {
	usdc := entities.MustToken(1, "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", "USDC", "USD Coin", 6)
	pool, err := entities.NewPool(
		entities.Ether, usdc, 500, 10, entities.AddressZero,
		mathx.GetSqrtRatioAtTick(0), big.NewInt(1e18), 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	mp, plan, err := uniswapv4sdk.BuildSwap(uniswapv4sdk.Swap{
		Pool:         pool,
		ZeroForOne:   true,
		AmountIn:     big.NewInt(1e15),
		AmountOutMin: big.NewInt(2000000),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.ActionsHex(); got != "0x060c0f" {
		t.Fatalf("unexpected actions %s", got)
	}
	if want := "0x" + hex(router.ExecuteNoDeadlineSelector()); mp.Calldata[:10] != want {
		t.Fatalf("unexpected execute selector %s, want %s", mp.Calldata[:10], want)
	}
	if mp.Value != "0x0" {
		t.Fatalf("unexpected value %s", mp.Value)
	}
}

func TestBuildSwapRejectsMissingAmounts(t *testing.T) {
	pool, err := entities.NewPool(
		entities.Ether,
		entities.MustToken(1, "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", "USDC", "USD Coin", 6),
		500, 10, entities.AddressZero, mathx.GetSqrtRatioAtTick(0), big.NewInt(1), 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := uniswapv4sdk.BuildSwap(uniswapv4sdk.Swap{Pool: pool, ZeroForOne: true}); err == nil {
		t.Fatal("expected an error for missing amounts")
	}
}

func TestBuildSwapExactOutShape(t *testing.T) {
	usdc := entities.MustToken(1, "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", "USDC", "USD Coin", 6)
	pool, err := entities.NewPool(
		entities.Ether, usdc, 500, 10, entities.AddressZero,
		mathx.GetSqrtRatioAtTick(0), big.NewInt(1e18), 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	mp, plan, err := uniswapv4sdk.BuildSwapExactOut(uniswapv4sdk.SwapExactOut{
		Pool:            pool,
		ZeroForOne:      true,
		AmountOut:       big.NewInt(2000000),
		AmountInMaximum: big.NewInt(1e15),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.ActionsHex(); got != "0x080c0f" {
		t.Fatalf("unexpected actions %s", got)
	}
	if want := "0x" + hex(router.ExecuteNoDeadlineSelector()); mp.Calldata[:10] != want {
		t.Fatalf("unexpected execute selector %s, want %s", mp.Calldata[:10], want)
	}
	if mp.Value != "0x0" {
		t.Fatalf("unexpected value %s", mp.Value)
	}
}

func TestBuildSwapExactOutRejectsMissingAmounts(t *testing.T) {
	pool, err := entities.NewPool(
		entities.Ether,
		entities.MustToken(1, "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", "USDC", "USD Coin", 6),
		500, 10, entities.AddressZero, mathx.GetSqrtRatioAtTick(0), big.NewInt(1), 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := uniswapv4sdk.BuildSwapExactOut(uniswapv4sdk.SwapExactOut{Pool: pool, ZeroForOne: true}); err == nil {
		t.Fatal("expected an error for missing amounts")
	}
}

func TestBuildRouteSwapExactOutShape(t *testing.T) {
	usdc := entities.MustToken(1, "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", "USDC", "USD Coin", 6)
	dai := entities.MustToken(1, "0x6B175474E89094C44Da98b954EedeAC495271d0F", "DAI", "Dai Stablecoin", 18)
	usdt := entities.MustToken(1, "0xdAC17F958D2ee523a2206206994597C13D831ec7", "USDT", "Tether USD", 6)

	first, err := entities.NewPool(usdc, dai, 100, 1, entities.AddressZero,
		mathx.GetSqrtRatioAtTick(-276324), big.NewInt(1e17), -276324)
	if err != nil {
		t.Fatal(err)
	}
	second, err := entities.NewPool(dai, usdt, 3000, 60, entities.AddressZero,
		mathx.GetSqrtRatioAtTick(-276297), big.NewInt(1e17), -276297)
	if err != nil {
		t.Fatal(err)
	}

	mp, plan, err := uniswapv4sdk.BuildRouteSwapExactOut(uniswapv4sdk.RouteExactOut{
		Pools:           []*entities.Pool{first, second},
		Input:           usdc,
		AmountOut:       big.NewInt(100_000_000),
		AmountInMaximum: big.NewInt(101_000_000),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.ActionsHex(); got != "0x090c0f" {
		t.Fatalf("unexpected actions %s", got)
	}
	if want := "0x" + hex(router.ExecuteNoDeadlineSelector()); mp.Calldata[:10] != want {
		t.Fatalf("unexpected execute selector %s, want %s", mp.Calldata[:10], want)
	}
}

func TestBuildRouteSwapExactOutRejectsBrokenChain(t *testing.T) {
	usdc := entities.MustToken(1, "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", "USDC", "USD Coin", 6)
	dai := entities.MustToken(1, "0x6B175474E89094C44Da98b954EedeAC495271d0F", "DAI", "Dai Stablecoin", 18)
	weth := entities.MustToken(1, "0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2", "WETH", "Wrapped Ether", 18)

	first, err := entities.NewPool(usdc, dai, 100, 1, entities.AddressZero,
		mathx.GetSqrtRatioAtTick(0), big.NewInt(1), 0)
	if err != nil {
		t.Fatal(err)
	}
	second, err := entities.NewPool(weth, usdc, 500, 10, entities.AddressZero,
		mathx.GetSqrtRatioAtTick(0), big.NewInt(1), 0)
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := uniswapv4sdk.BuildRouteSwapExactOut(uniswapv4sdk.RouteExactOut{
		Pools:           []*entities.Pool{first, second},
		Input:           usdc,
		AmountOut:       big.NewInt(1),
		AmountInMaximum: big.NewInt(1),
	}); err == nil {
		t.Fatal("expected an error for a route whose pools do not chain")
	}
}

func TestBuildRouteSwapShape(t *testing.T) {
	usdc := entities.MustToken(1, "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", "USDC", "USD Coin", 6)
	dai := entities.MustToken(1, "0x6B175474E89094C44Da98b954EedeAC495271d0F", "DAI", "Dai Stablecoin", 18)
	usdt := entities.MustToken(1, "0xdAC17F958D2ee523a2206206994597C13D831ec7", "USDT", "Tether USD", 6)

	first, err := entities.NewPool(usdc, dai, 100, 1, entities.AddressZero,
		mathx.GetSqrtRatioAtTick(-276324), big.NewInt(1e17), -276324)
	if err != nil {
		t.Fatal(err)
	}
	second, err := entities.NewPool(dai, usdt, 3000, 60, entities.AddressZero,
		mathx.GetSqrtRatioAtTick(-276297), big.NewInt(1e17), -276297)
	if err != nil {
		t.Fatal(err)
	}

	mp, plan, err := uniswapv4sdk.BuildRouteSwap(uniswapv4sdk.Route{
		Pools:        []*entities.Pool{first, second},
		Input:        usdc,
		AmountIn:     big.NewInt(100_000_000),
		AmountOutMin: big.NewInt(0),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.ActionsHex(); got != "0x070c0f" {
		t.Fatalf("unexpected actions %s", got)
	}
	if want := "0x" + hex(router.ExecuteNoDeadlineSelector()); mp.Calldata[:10] != want {
		t.Fatalf("unexpected execute selector %s, want %s", mp.Calldata[:10], want)
	}
}

func TestBuildRouteSwapRejectsBrokenChain(t *testing.T) {
	usdc := entities.MustToken(1, "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", "USDC", "USD Coin", 6)
	dai := entities.MustToken(1, "0x6B175474E89094C44Da98b954EedeAC495271d0F", "DAI", "Dai Stablecoin", 18)
	weth := entities.MustToken(1, "0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2", "WETH", "Wrapped Ether", 18)

	first, err := entities.NewPool(usdc, dai, 100, 1, entities.AddressZero,
		mathx.GetSqrtRatioAtTick(0), big.NewInt(1), 0)
	if err != nil {
		t.Fatal(err)
	}
	// The second pool does not contain DAI, so the route cannot continue.
	second, err := entities.NewPool(weth, usdc, 500, 10, entities.AddressZero,
		mathx.GetSqrtRatioAtTick(0), big.NewInt(1), 0)
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := uniswapv4sdk.BuildRouteSwap(uniswapv4sdk.Route{
		Pools:        []*entities.Pool{first, second},
		Input:        usdc,
		AmountIn:     big.NewInt(1),
		AmountOutMin: big.NewInt(0),
	}); err == nil {
		t.Fatal("expected an error for a route whose pools do not chain")
	}
}

func TestBuildRouteSwapRejectsEmptyRoute(t *testing.T) {
	if _, _, err := uniswapv4sdk.BuildRouteSwap(uniswapv4sdk.Route{
		Input:        entities.Ether,
		AmountIn:     big.NewInt(1),
		AmountOutMin: big.NewInt(0),
	}); err == nil {
		t.Fatal("expected an error for a route with no pools")
	}
}
