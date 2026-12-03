package entities

import (
	"fmt"
	"math/big"

	"github.com/JackCC703/uniswap-v4-sdk-go/mathx"
)

// Position is liquidity in a tick range of one pool, and the token amounts it
// corresponds to. It is the input to the PositionManager builders: mint and
// increase need the maximum amounts to send, decrease and burn the minimum
// amounts to receive.
type Position struct {
	Pool      *Pool
	TickLower int32
	TickUpper int32
	Liquidity *big.Int
}

// NewPosition validates the range against the pool's tick spacing and the
// global tick bounds.
func NewPosition(pool *Pool, tickLower, tickUpper int32, liquidity *big.Int) (*Position, error) {
	if pool == nil {
		return nil, fmt.Errorf("position: pool is required")
	}
	if liquidity == nil || liquidity.Sign() <= 0 {
		return nil, fmt.Errorf("position: liquidity must be positive")
	}
	if tickLower >= tickUpper {
		return nil, fmt.Errorf("position: tickLower %d must be below tickUpper %d", tickLower, tickUpper)
	}
	if tickLower < mathx.MinTick || tickUpper > mathx.MaxTick {
		return nil, fmt.Errorf("position: range %d..%d outside the allowable ticks", tickLower, tickUpper)
	}
	spacing := int64(pool.TickSpacing)
	if int64(tickLower)%spacing != 0 || int64(tickUpper)%spacing != 0 {
		return nil, fmt.Errorf("position: ticks must be multiples of the pool tick spacing %d", pool.TickSpacing)
	}
	return &Position{Pool: pool, TickLower: tickLower, TickUpper: tickUpper, Liquidity: new(big.Int).Set(liquidity)}, nil
}

// Amounts returns the tokens the liquidity is worth at the current pool price,
// rounded down: what a decrease or burn would return.
func (p *Position) Amounts() (amount0, amount1 *big.Int) {
	return p.amountsAt(p.Pool, false)
}

// MintAmounts returns the tokens needed to enter the position at the current
// price, rounded up: what a mint or increase would take.
func (p *Position) MintAmounts() (amount0, amount1 *big.Int) {
	return p.amountsAt(p.Pool, true)
}

// MintAmountsWithSlippage returns the maximum amount of each token a mint or
// increase may send if the price moves by tolerance. In v4 slippage on entry is
// bounded by maximum amounts: amount1 is largest when the price slips up,
// amount0 when it slips down.
func (p *Position) MintAmountsWithSlippage(tolerance *big.Rat) (amount0, amount1 *big.Int) {
	lower, upper := p.ratiosAfterSlippage(tolerance)
	_, amount1 = p.amountsAt(counterfactual(p.Pool, upper), true)
	amount0, _ = p.amountsAt(counterfactual(p.Pool, lower), true)
	return amount0, amount1
}

// BurnAmountsWithSlippage returns the minimum amount of each token a decrease
// or burn should request if the price moves by tolerance: amount0 is smallest
// when the price slips up, amount1 when it slips down.
func (p *Position) BurnAmountsWithSlippage(tolerance *big.Rat) (amount0, amount1 *big.Int) {
	lower, upper := p.ratiosAfterSlippage(tolerance)
	amount0, _ = p.amountsAt(counterfactual(p.Pool, upper), false)
	_, amount1 = p.amountsAt(counterfactual(p.Pool, lower), false)
	return amount0, amount1
}

// amountsAt computes the token amounts of the range at a pool price. roundUp
// selects entry amounts (true) or exit amounts (false).
func (p *Position) amountsAt(pool *Pool, roundUp bool) (amount0, amount1 *big.Int) {
	zero := big.NewInt(0)
	tick := pool.TickCurrent
	sqrtLower := mathx.GetSqrtRatioAtTick(int(p.TickLower))
	sqrtUpper := mathx.GetSqrtRatioAtTick(int(p.TickUpper))

	switch {
	case tick < int(p.TickLower):
		return mathx.GetAmount0Delta(sqrtLower, sqrtUpper, p.Liquidity, roundUp), zero
	case tick < int(p.TickUpper):
		return mathx.GetAmount0Delta(pool.SqrtRatioX96, sqrtUpper, p.Liquidity, roundUp),
			mathx.GetAmount1Delta(sqrtLower, pool.SqrtRatioX96, p.Liquidity, roundUp)
	default:
		return zero, mathx.GetAmount1Delta(sqrtLower, sqrtUpper, p.Liquidity, roundUp)
	}
}

// ratiosAfterSlippage returns the sqrt ratios at price*(1-tolerance) and
// price*(1+tolerance), clamped to the range a pool can represent.
func (p *Position) ratiosAfterSlippage(tolerance *big.Rat) (lower, upper *big.Int) {
	if tolerance == nil {
		tolerance = new(big.Rat)
	}
	if tolerance.Sign() < 0 || tolerance.Cmp(big.NewRat(1, 1)) >= 0 {
		tolerance = new(big.Rat)
	}
	num, den := tolerance.Num(), tolerance.Denom()

	// price = sqrtRatioX96^2 / 2^192. Slipping the price multiplies the
	// numerator by (den-num) or (den+num) over den, and encodeSqrtRatioX96
	// scales the result back by 2^192 before taking the square root.
	priceNum := new(big.Int).Mul(p.Pool.SqrtRatioX96, p.Pool.SqrtRatioX96)
	one92 := new(big.Int).Lsh(big.NewInt(1), 192)

	lowerNum := new(big.Int).Mul(priceNum, new(big.Int).Sub(den, num))
	lowerDen := new(big.Int).Mul(one92, den)
	upperNum := new(big.Int).Mul(priceNum, new(big.Int).Add(den, num))
	upperDen := new(big.Int).Mul(one92, den)

	lower = encodeSqrtRatioX96(lowerNum, lowerDen)
	upper = encodeSqrtRatioX96(upperNum, upperDen)
	if lower.Cmp(mathx.MinSqrtRatio) <= 0 {
		lower = new(big.Int).Add(mathx.MinSqrtRatio, big.NewInt(1))
	}
	if upper.Cmp(mathx.MaxSqrtRatio) >= 0 {
		upper = new(big.Int).Sub(mathx.MaxSqrtRatio, big.NewInt(1))
	}
	return lower, upper
}

// encodeSqrtRatioX96 computes sqrt(amount1 * 2^192 / amount0), rounding down.
func encodeSqrtRatioX96(amount1, amount0 *big.Int) *big.Int {
	ratio := new(big.Int).Lsh(amount1, 192)
	ratio.Quo(ratio, amount0)
	return new(big.Int).Sqrt(ratio)
}

// counterfactual returns the pool at another sqrt price, with the tick derived
// from it. Liquidity is irrelevant to the amount formulas, so it is zeroed.
func counterfactual(pool *Pool, sqrtRatioX96 *big.Int) *Pool {
	return &Pool{
		Currency0:    pool.Currency0,
		Currency1:    pool.Currency1,
		Fee:          pool.Fee,
		TickSpacing:  pool.TickSpacing,
		Hooks:        pool.Hooks,
		SqrtRatioX96: sqrtRatioX96,
		Liquidity:    big.NewInt(0),
		TickCurrent:  mathx.GetTickAtSqrtRatio(sqrtRatioX96),
	}
}
