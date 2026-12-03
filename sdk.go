// Package uniswapv4sdk is a native Go SDK for Uniswap v4.
//
// It is ported from, and checked against, the TypeScript @uniswap/v4-sdk and
// @uniswap/universal-router-sdk. The aim is parity rather than similarity:
// every byte the Go code encodes for a plan is compared against the TS output,
// so a divergence fails the build instead of surfacing as a reverted swap.
//
// The packages split the way the reference does:
//
//	mathx     tick and sqrt-price math, ported bit for bit
//	abi       minimal ABI encoder (addresses, ints, bools, bytes, tuples)
//	entities  currencies, pool keys, pool IDs, hook permissions
//	planner   v4 actions: SWAP_EXACT_IN_SINGLE, SETTLE_ALL, TAKE_ALL, ...
//	router    Universal Router commands and execute() calldata
//
// A single-pool exact-input swap:
//
//	pool, _ := entities.NewPool(entities.Ether, usdc, 500, 10,
//		entities.AddressZero, sqrtRatioX96, liquidity, tickCurrent)
//	mp, err := uniswapv4sdk.BuildSwap(uniswapv4sdk.Swap{
//		Pool:          pool,
//		ZeroForOne:    true,
//		AmountIn:      big.NewInt(1e15),
//		AmountOutMin:  big.NewInt(2_000_000),
//		Recipient:     me,
//	})
package uniswapv4sdk

import (
	"fmt"
	"math/big"

	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
	"github.com/JackCC703/uniswap-v4-sdk-go/planner"
	"github.com/JackCC703/uniswap-v4-sdk-go/router"
)

// Swap describes a single-pool exact-input swap.
type Swap struct {
	// Pool supplies the key, currencies and current price limit.
	Pool *entities.Pool
	// ZeroForOne is the swap direction: true sells currency0 for currency1.
	ZeroForOne bool
	// AmountIn is the exact input amount, in the input currency's base units.
	AmountIn *big.Int
	// AmountOutMin is the slippage floor, in the output currency's base units.
	AmountOutMin *big.Int
	// HookData is appended to the swap action; nil for hooks that take none.
	HookData []byte
	// RouterVersion selects the swap struct ABI. Zero value means UR 2.0, which
	// is what routers deployed before mid-2025 accept.
	RouterVersion planner.URVersion
}

// BuildSwap returns Universal Router execute() calldata for an exact-input
// swap, plus the v4 plan it encoded.
//
// The action sequence is SWAP_EXACT_IN_SINGLE, SETTLE_ALL, TAKE_ALL — the same
// sequence the TS SDK's V4Planner emits, so the calldata matches byte for byte.
//
// Both sides of the swap belong to the transaction sender: SETTLE_ALL pulls the
// input from it through Permit2, and TAKE_ALL has no recipient, so the output is
// paid to it as well. Send the transaction from the address that should end up
// with the output.
func BuildSwap(s Swap) (router.MethodParameters, *planner.Plan, error) {
	if s.Pool == nil {
		return router.MethodParameters{}, nil, fmt.Errorf("uniswapv4sdk: nil pool")
	}
	if s.AmountIn == nil || s.AmountOutMin == nil {
		return router.MethodParameters{}, nil, fmt.Errorf("uniswapv4sdk: amounts are required")
	}
	if s.RouterVersion == "" {
		s.RouterVersion = planner.V2_0
	}

	in, out := s.Pool.Currency0, s.Pool.Currency1
	if !s.ZeroForOne {
		in, out = out, in
	}

	plan := planner.NewPlan(s.RouterVersion)
	if err := plan.AddSwapExactInSingle(planner.SwapExactInSingleParams{
		PoolKey:          s.Pool.Key(),
		ZeroForOne:       s.ZeroForOne,
		AmountIn:         s.AmountIn,
		AmountOutMinimum: s.AmountOutMin,
		HookData:         s.HookData,
	}); err != nil {
		return router.MethodParameters{}, nil, err
	}
	if err := plan.AddSettleAll(addressOf(in), s.AmountIn); err != nil {
		return router.MethodParameters{}, nil, err
	}
	if err := plan.AddTakeAll(addressOf(out), big.NewInt(0)); err != nil {
		return router.MethodParameters{}, nil, err
	}

	rp := router.NewRoutePlanner()
	if err := rp.AddV4Swap(plan); err != nil {
		return router.MethodParameters{}, nil, err
	}
	mp, err := rp.Execute(nil)
	if err != nil {
		return router.MethodParameters{}, nil, err
	}
	return mp, plan, nil
}

// SwapExactOut describes a single-pool exact-output swap: the output amount is
// fixed and the input is bounded by AmountInMaximum.
type SwapExactOut struct {
	// Pool supplies the key, currencies and current price limit.
	Pool *entities.Pool
	// ZeroForOne is the swap direction: true sells currency0 for currency1.
	ZeroForOne bool
	// AmountOut is the exact output amount, in the output currency's base units.
	AmountOut *big.Int
	// AmountInMaximum is the most input the caller will pay, in the input
	// currency's base units. The swap reverts if the exact output costs more.
	AmountInMaximum *big.Int
	// HookData is appended to the swap action; nil for hooks that take none.
	HookData []byte
	// RouterVersion selects the swap struct ABI. Zero value means UR 2.0.
	RouterVersion planner.URVersion
}

// BuildSwapExactOut returns Universal Router execute() calldata for an
// exact-output swap, plus the v4 plan it encoded.
//
// The action sequence is SWAP_EXACT_OUT_SINGLE, SETTLE_ALL, TAKE_ALL. The swap
// fixes the output and leaves the input unknown until execution, so SETTLE_ALL
// is bounded by AmountInMaximum rather than a known amount, and the whole
// output delta is taken.
func BuildSwapExactOut(s SwapExactOut) (router.MethodParameters, *planner.Plan, error) {
	if s.Pool == nil {
		return router.MethodParameters{}, nil, fmt.Errorf("uniswapv4sdk: nil pool")
	}
	if s.AmountOut == nil || s.AmountInMaximum == nil {
		return router.MethodParameters{}, nil, fmt.Errorf("uniswapv4sdk: amounts are required")
	}
	if s.RouterVersion == "" {
		s.RouterVersion = planner.V2_0
	}

	in, out := s.Pool.Currency0, s.Pool.Currency1
	if !s.ZeroForOne {
		in, out = out, in
	}

	plan := planner.NewPlan(s.RouterVersion)
	if err := plan.AddSwapExactOutSingle(planner.SwapExactOutSingleParams{
		PoolKey:         s.Pool.Key(),
		ZeroForOne:      s.ZeroForOne,
		AmountOut:       s.AmountOut,
		AmountInMaximum: s.AmountInMaximum,
		HookData:        s.HookData,
	}); err != nil {
		return router.MethodParameters{}, nil, err
	}
	if err := plan.AddSettleAll(addressOf(in), s.AmountInMaximum); err != nil {
		return router.MethodParameters{}, nil, err
	}
	if err := plan.AddTakeAll(addressOf(out), big.NewInt(0)); err != nil {
		return router.MethodParameters{}, nil, err
	}

	rp := router.NewRoutePlanner()
	if err := rp.AddV4Swap(plan); err != nil {
		return router.MethodParameters{}, nil, err
	}
	mp, err := rp.Execute(nil)
	if err != nil {
		return router.MethodParameters{}, nil, err
	}
	return mp, plan, nil
}

// Route defines an exact-input swap across one or more pools, in order.
//
// The pools must chain: the output currency of each one is the input of the
// next, which is what the router's path encoding assumes. Unlike a single-pool
// swap there is no direction field — the router works each hop's direction out
// from the currencies in the path.
type Route struct {
	// Pools are in swap order.
	Pools []*entities.Pool
	// Input is the currency entering the first pool.
	Input entities.Currency
	// AmountIn is the exact input amount, in Input's base units.
	AmountIn *big.Int
	// AmountOutMin is the slippage floor, in the last pool's output units.
	AmountOutMin *big.Int
	// MinHopPriceX36 is the per-hop price limit, one entry per pool. Only
	// encoded for UR 2.1.1 and later; nil means no limit.
	MinHopPriceX36 []*big.Int
	// RouterVersion selects the swap struct ABI; zero means UR 2.0.
	RouterVersion planner.URVersion
}

// BuildRouteSwap returns Universal Router execute() calldata for a route, plus
// the v4 plan it encoded.
//
// The action sequence is SWAP_EXACT_IN, SETTLE_ALL, TAKE_ALL — the same one the
// TS SDK emits for a multi-hop trade. Every hop's PathKey carries the currency
// that hop produces, its pool's fee, tick spacing and hooks, and empty hook
// data, which is what @uniswap/v4-sdk's encodeRouteToPath produces.
func BuildRouteSwap(r Route) (router.MethodParameters, *planner.Plan, error) {
	if len(r.Pools) == 0 {
		return router.MethodParameters{}, nil, fmt.Errorf("uniswapv4sdk: route needs at least one pool")
	}
	if r.Input == nil {
		return router.MethodParameters{}, nil, fmt.Errorf("uniswapv4sdk: route input currency is required")
	}
	if r.AmountIn == nil || r.AmountOutMin == nil {
		return router.MethodParameters{}, nil, fmt.Errorf("uniswapv4sdk: amounts are required")
	}
	if r.RouterVersion == "" {
		r.RouterVersion = planner.V2_0
	}
	if len(r.MinHopPriceX36) != 0 && len(r.MinHopPriceX36) != len(r.Pools) {
		return router.MethodParameters{}, nil, fmt.Errorf(
			"uniswapv4sdk: %d minHopPriceX36 values for %d pools", len(r.MinHopPriceX36), len(r.Pools))
	}

	ins, cur, err := routeChain(r.Pools, r.Input)
	if err != nil {
		return router.MethodParameters{}, nil, err
	}
	path := make([]planner.PathKey, 0, len(r.Pools))
	for i, p := range r.Pools {
		// Exact input names the currency each hop produces: the far side of the
		// pool it leaves.
		next := p.Currency1
		if next.Address() == ins[i].Address() {
			next = p.Currency0
		}
		path = append(path, planner.PathKey{
			IntermediateCurrency: addressOf(next),
			Fee:                  p.Fee,
			TickSpacing:          p.TickSpacing,
			Hooks:                p.Hooks,
		})
	}

	plan := planner.NewPlan(r.RouterVersion)
	if err := plan.AddSwapExactIn(planner.SwapExactInParams{
		CurrencyIn:       addressOf(r.Input),
		Path:             path,
		MinHopPriceX36:   r.MinHopPriceX36,
		AmountIn:         r.AmountIn,
		AmountOutMinimum: r.AmountOutMin,
	}); err != nil {
		return router.MethodParameters{}, nil, err
	}
	if err := plan.AddSettleAll(addressOf(r.Input), r.AmountIn); err != nil {
		return router.MethodParameters{}, nil, err
	}
	if err := plan.AddTakeAll(addressOf(cur), big.NewInt(0)); err != nil {
		return router.MethodParameters{}, nil, err
	}

	rp := router.NewRoutePlanner()
	if err := rp.AddV4Swap(plan); err != nil {
		return router.MethodParameters{}, nil, err
	}
	mp, err := rp.Execute(nil)
	if err != nil {
		return router.MethodParameters{}, nil, err
	}
	return mp, plan, nil
}

// RouteExactOut describes an exact-output swap across one or more pools, in
// order. The output currency is the far side of the last pool; the amounts are
// exact out, bounded in.
type RouteExactOut struct {
	// Pools are in swap order.
	Pools []*entities.Pool
	// Input is the currency entering the first pool.
	Input entities.Currency
	// AmountOut is the exact output amount, in the last pool's output currency.
	AmountOut *big.Int
	// AmountInMaximum bounds the total input, in Input's base units.
	AmountInMaximum *big.Int
	// MinHopPriceX36 is one per hop, only encoded from UR 2.1.1 on.
	MinHopPriceX36 []*big.Int
	// RouterVersion selects the swap struct ABI. Zero value means UR 2.0.
	RouterVersion planner.URVersion
}

// BuildRouteSwapExactOut returns Universal Router execute() calldata for an
// exact-output route, plus the v4 plan it encoded.
//
// The action sequence is SWAP_EXACT_OUT, SETTLE_ALL, TAKE_ALL. The path differs
// from an exact-input route: @uniswap/v4-sdk's encodeRouteToPath(route, true)
// walks from the output side, which comes out as one key per pool, in forward
// order, naming the currency that enters that pool. Exact input names the
// currency each hop produces instead.
func BuildRouteSwapExactOut(r RouteExactOut) (router.MethodParameters, *planner.Plan, error) {
	if len(r.Pools) == 0 {
		return router.MethodParameters{}, nil, fmt.Errorf("uniswapv4sdk: route needs at least one pool")
	}
	if r.Input == nil {
		return router.MethodParameters{}, nil, fmt.Errorf("uniswapv4sdk: route input currency is required")
	}
	if r.AmountOut == nil || r.AmountInMaximum == nil {
		return router.MethodParameters{}, nil, fmt.Errorf("uniswapv4sdk: amounts are required")
	}
	if r.RouterVersion == "" {
		r.RouterVersion = planner.V2_0
	}
	if len(r.MinHopPriceX36) != 0 && len(r.MinHopPriceX36) != len(r.Pools) {
		return router.MethodParameters{}, nil, fmt.Errorf(
			"uniswapv4sdk: %d minHopPriceX36 values for %d pools", len(r.MinHopPriceX36), len(r.Pools))
	}

	ins, out, err := routeChain(r.Pools, r.Input)
	if err != nil {
		return router.MethodParameters{}, nil, err
	}
	path := make([]planner.PathKey, 0, len(r.Pools))
	for i, p := range r.Pools {
		path = append(path, planner.PathKey{
			IntermediateCurrency: addressOf(ins[i]),
			Fee:                  p.Fee,
			TickSpacing:          p.TickSpacing,
			Hooks:                p.Hooks,
		})
	}

	plan := planner.NewPlan(r.RouterVersion)
	if err := plan.AddSwapExactOut(planner.SwapExactOutParams{
		CurrencyOut:     addressOf(out),
		Path:            path,
		MinHopPriceX36:  r.MinHopPriceX36,
		AmountOut:       r.AmountOut,
		AmountInMaximum: r.AmountInMaximum,
	}); err != nil {
		return router.MethodParameters{}, nil, err
	}
	if err := plan.AddSettleAll(addressOf(r.Input), r.AmountInMaximum); err != nil {
		return router.MethodParameters{}, nil, err
	}
	if err := plan.AddTakeAll(addressOf(out), big.NewInt(0)); err != nil {
		return router.MethodParameters{}, nil, err
	}

	rp := router.NewRoutePlanner()
	if err := rp.AddV4Swap(plan); err != nil {
		return router.MethodParameters{}, nil, err
	}
	mp, err := rp.Execute(nil)
	if err != nil {
		return router.MethodParameters{}, nil, err
	}
	return mp, plan, nil
}

// routeChain checks that the pools chain from input and returns each pool's
// input currency plus the final output currency.
func routeChain(pools []*entities.Pool, input entities.Currency) ([]entities.Currency, entities.Currency, error) {
	ins := make([]entities.Currency, len(pools))
	cur := input
	for i, p := range pools {
		if p == nil {
			return nil, nil, fmt.Errorf("uniswapv4sdk: route pool %d is nil", i)
		}
		if !p.Involves(cur) {
			return nil, nil, fmt.Errorf("uniswapv4sdk: route pool %d (%s/%s) does not contain %s",
				i, p.Currency0.Symbol(), p.Currency1.Symbol(), cur.Symbol())
		}
		ins[i] = cur
		next := p.Currency1
		if next.Address() == cur.Address() {
			next = p.Currency0
		}
		if next.Address() == cur.Address() {
			return nil, nil, fmt.Errorf("uniswapv4sdk: route pool %d has the same currency on both sides", i)
		}
		cur = next
	}
	return ins, cur, nil
}

func addressOf(c entities.Currency) string {
	if c.IsNative() {
		return entities.AddressZero
	}
	return c.Address()
}
