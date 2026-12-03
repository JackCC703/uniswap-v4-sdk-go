package mathx

import "math/big"

// SqrtPriceMath ports @uniswap/v3-sdk's SqrtPriceMath: the token-amount and
// next-price formulas the pool uses for every swap step.
type SqrtPriceMath struct{}

const (
	// DefaultAmount is the amountOut sentinel used by quote callers.
	DefaultAmount = 0
)

// GetAmount0Delta returns the amount of currency0 between two sqrt ratios for a
// given liquidity, rounding up or down as the pool does.
func GetAmount0Delta(sqrtRatioAX96, sqrtRatioBX96, liquidity *big.Int, roundUp bool) *big.Int {
	a, b := sqrtRatioAX96, sqrtRatioBX96
	if a.Cmp(b) > 0 {
		a, b = b, a
	}
	numerator1 := new(big.Int).Lsh(liquidity, 96)
	numerator2 := new(big.Int).Sub(b, a)

	if roundUp {
		inner := mulDivRoundingUp(numerator1, numerator2, b)
		return mulDivRoundingUp(inner, one, a)
	}
	n := new(big.Int).Mul(numerator1, numerator2)
	n.Quo(n, b)
	return n.Quo(n, a)
}

// GetAmount1Delta returns the amount of currency1 between two sqrt ratios.
func GetAmount1Delta(sqrtRatioAX96, sqrtRatioBX96, liquidity *big.Int, roundUp bool) *big.Int {
	a, b := sqrtRatioAX96, sqrtRatioBX96
	if a.Cmp(b) > 0 {
		a, b = b, a
	}
	diff := new(big.Int).Sub(b, a)
	if roundUp {
		return mulDivRoundingUp(liquidity, diff, Q96)
	}
	n := new(big.Int).Mul(liquidity, diff)
	return n.Quo(n, Q96)
}

// GetNextSqrtPriceFromInput returns the sqrt price after swapping amountIn.
func GetNextSqrtPriceFromInput(sqrtPX96, liquidity, amountIn *big.Int, zeroForOne bool) *big.Int {
	if sqrtPX96.Sign() <= 0 {
		panic("mathx: zero sqrt price")
	}
	if liquidity.Sign() <= 0 {
		panic("mathx: zero liquidity")
	}
	if zeroForOne {
		return nextFromAmount0Up(sqrtPX96, liquidity, amountIn, true)
	}
	return nextFromAmount1Down(sqrtPX96, liquidity, amountIn, true)
}

// GetNextSqrtPriceFromOutput returns the sqrt price after swapping amountOut.
func GetNextSqrtPriceFromOutput(sqrtPX96, liquidity, amountOut *big.Int, zeroForOne bool) *big.Int {
	if sqrtPX96.Sign() <= 0 {
		panic("mathx: zero sqrt price")
	}
	if liquidity.Sign() <= 0 {
		panic("mathx: zero liquidity")
	}
	if zeroForOne {
		return nextFromAmount1Down(sqrtPX96, liquidity, amountOut, false)
	}
	return nextFromAmount0Up(sqrtPX96, liquidity, amountOut, false)
}

// multiplyIn256 and addIn256 reproduce the 256-bit wraparound the on-chain math
// relies on for its overflow checks. Both are checked by comparing the quotient
// afterwards, so the wrapping behaviour must be faithful.
func multiplyIn256(x, y *big.Int) *big.Int {
	p := new(big.Int).Mul(x, y)
	return p.And(p, MaxUint256)
}

func addIn256(x, y *big.Int) *big.Int {
	s := new(big.Int).Add(x, y)
	return s.And(s, MaxUint256)
}

func nextFromAmount0Up(sqrtPX96, liquidity, amount *big.Int, add bool) *big.Int {
	if amount.Sign() == 0 {
		return Clone(sqrtPX96)
	}
	numerator1 := new(big.Int).Lsh(liquidity, 96)

	if add {
		product := multiplyIn256(amount, sqrtPX96)
		if new(big.Int).Quo(product, amount).Cmp(sqrtPX96) == 0 {
			denominator := addIn256(numerator1, product)
			if denominator.Cmp(numerator1) >= 0 {
				return mulDivRoundingUp(numerator1, sqrtPX96, denominator)
			}
		}
		// fallback: numerator1 / (numerator1 / sqrtPX96 + amount)
		denom := new(big.Int).Add(new(big.Int).Quo(numerator1, sqrtPX96), amount)
		return mulDivRoundingUp(numerator1, one, denom)
	}

	product := multiplyIn256(amount, sqrtPX96)
	if new(big.Int).Quo(product, amount).Cmp(sqrtPX96) != 0 {
		panic("mathx: overflow in amount0 delta")
	}
	if numerator1.Cmp(product) <= 0 {
		panic("mathx: sqrt price underflow")
	}
	denominator := new(big.Int).Sub(numerator1, product)
	return mulDivRoundingUp(numerator1, sqrtPX96, denominator)
}

func nextFromAmount1Down(sqrtPX96, liquidity, amount *big.Int, add bool) *big.Int {
	if add {
		var quotient *big.Int
		if amount.Cmp(MaxUint160) <= 0 {
			quotient = new(big.Int).Quo(new(big.Int).Lsh(amount, 96), liquidity)
		} else {
			quotient = new(big.Int).Quo(new(big.Int).Mul(amount, Q96), liquidity)
		}
		return new(big.Int).Add(sqrtPX96, quotient)
	}
	quotient := mulDivRoundingUp(amount, Q96, liquidity)
	if sqrtPX96.Cmp(quotient) <= 0 {
		panic("mathx: sqrt price underflow")
	}
	return new(big.Int).Sub(sqrtPX96, quotient)
}
