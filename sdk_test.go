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
		Recipient:    "0x0000000000000000000000000000000000000002",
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
