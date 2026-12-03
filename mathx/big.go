// Package mathx contains the fixed-point primitives the rest of the SDK is
// built on. Every function mirrors the TypeScript reference implementation
// (@uniswap/sdk-core, @uniswap/v3-sdk) operation for operation, so results are
// bit-identical rather than merely close.
package mathx

import "math/big"

var (
	// Q96 is 2^96, the fixed-point denominator used by sqrt ratios.
	Q96 = new(big.Int).Lsh(big.NewInt(1), 96)
	// Q192 is 2^192.
	Q192 = new(big.Int).Lsh(big.NewInt(1), 192)

	one = big.NewInt(1)
)

// MaxUint256 is 2^256-1.
var MaxUint256 = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), one)

// MaxUint160 is 2^160-1.
var MaxUint160 = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 160), one)

// MaxInt256 is 2^255-1, the largest signed 256-bit integer.
var MaxInt256 = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), one)

// MinInt256 is -2^255.
var MinInt256 = new(big.Int).Neg(new(big.Int).Lsh(big.NewInt(1), 255))

// Big is a shorthand for parsing a decimal or 0x-prefixed integer literal at
// package level. It panics on malformed input, which is a programming error.
func Big(s string) *big.Int {
	v, ok := new(big.Int).SetString(s, 0)
	if !ok {
		panic("mathx: invalid integer literal " + s)
	}
	return v
}

// Pow10 returns 10^n.
func Pow10(n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}

// Clone returns a copy of v so callers never alias shared inputs.
func Clone(v *big.Int) *big.Int { return new(big.Int).Set(v) }

// mulDiv computes floor(a*b/c) for unsigned a, b and positive c.
//
// The reference uses PRBMath.mulDiv semantics where the intermediate product is
// 512 bits wide, so a plain big.Int multiply is the faithful port: Go's big.Int
// has no width limit to overflow.
func mulDiv(a, b, c *big.Int) *big.Int {
	if c.Sign() == 0 {
		panic("mathx: division by zero")
	}
	num := new(big.Int).Mul(a, b)
	return num.Quo(num, c) // Quo truncates toward zero; all inputs here are non-negative
}

// mulDivRoundingUp computes ceil(a*b/c).
func mulDivRoundingUp(a, b, c *big.Int) *big.Int {
	r := mulDiv(a, b, c)
	if mod := new(big.Int).Mod(new(big.Int).Mul(a, b), c); mod.Sign() != 0 {
		r.Add(r, one)
	}
	return r
}

// divRoundingUp computes ceil(a/b) for non-negative a and positive b.
func divRoundingUp(a, b *big.Int) *big.Int {
	q, r := new(big.Int).QuoRem(a, b, new(big.Int))
	if r.Sign() != 0 {
		q.Add(q, one)
	}
	return q
}
