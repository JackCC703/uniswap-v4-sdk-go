package mathx

import "math/big"

// MostSignificantBit returns the index of the highest set bit of x, matching
// @uniswap/v3-sdk's mostSignificantBit. x must be in (0, MaxUint256].
func MostSignificantBit(x *big.Int) int {
	if x.Sign() <= 0 {
		panic("mathx: msb of non-positive value")
	}
	if x.Cmp(MaxUint256) > 0 {
		panic("mathx: msb value exceeds uint256")
	}
	return x.BitLen() - 1
}

// TickMath holds the v3/v4 tick <-> sqrt-ratio conversions.
type TickMath struct{}

const (
	// MinTick is the lowest tick any pool may use.
	MinTick = -887272
	// MaxTick is the highest tick any pool may use.
	MaxTick = -MinTick
)

var (
	// MinSqrtRatio is the sqrt ratio Q64.96 at MinTick.
	MinSqrtRatio = Big("4295128739")
	// MaxSqrtRatio is the sqrt ratio Q64.96 at MaxTick.
	MaxSqrtRatio = Big("1461446703485210103287273052203988822378723970342")

	q32 = new(big.Int).Lsh(big.NewInt(1), 32)
)

// getSqrtRatioAtTick constants, in the same order as the reference if-chain.
var sqrtRatioMultipliers = []struct {
	bit     uint
	mulBy   string
	initial bool
}{
	{0x1, "0xfffcb933bd6fad37aa2d162d1a594001", true},
	{0x2, "0xfff97272373d413259a46990580e213a", false},
	{0x4, "0xfff2e50f5f656932ef12357cf3c7fdcc", false},
	{0x8, "0xffe5caca7e10e4e61c3624eaa0941cd0", false},
	{0x10, "0xffcb9843d60f6159c9db58835c926644", false},
	{0x20, "0xff973b41fa98c081472e6896dfb254c0", false},
	{0x40, "0xff2ea16466c96a3843ec78b326b52861", false},
	{0x80, "0xfe5dee046a99a2a811c461f1969c3053", false},
	{0x100, "0xfcbe86c7900a88aedcffc83b479aa3a4", false},
	{0x200, "0xf987a7253ac413176f2b074cf7815e54", false},
	{0x400, "0xf3392b0822b70005940c7a398e4b70f3", false},
	{0x800, "0xe7159475a2c29b7443b29c7fa6e889d9", false},
	{0x1000, "0xd097f3bdfd2022b8845ad8f792aa5825", false},
	{0x2000, "0xa9f746462d870fdf8a65dc1f90e061e5", false},
	{0x4000, "0x70d869a156d2a1b890bb3df62baf32f7", false},
	{0x8000, "0x31be135f97d08fd981231505542fcfa6", false},
	{0x10000, "0x9aa508b5b7a84e1c677de54f3e99bc9", false},
	{0x20000, "0x5d6af8dedb81196699c329225ee604", false},
	{0x40000, "0x2216e584f5fa1ea926041bedfe98", false},
	{0x80000, "0x48a170391f7dc42444e8fa2", false},
}

// GetSqrtRatioAtTick returns sqrt(1.0001^tick) as a Q64.96 fixed-point value.
func GetSqrtRatioAtTick(tick int) *big.Int {
	if tick < MinTick || tick > MaxTick {
		panic("mathx: tick out of range")
	}
	absTick := tick
	if absTick < 0 {
		absTick = -absTick
	}

	ratio := Big("0x100000000000000000000000000000000")
	if absTick&0x1 != 0 {
		ratio = Big("0xfffcb933bd6fad37aa2d162d1a594001")
	}
	for _, m := range sqrtRatioMultipliers {
		if m.initial {
			continue
		}
		if absTick&int(m.bit) != 0 {
			ratio = mulShift(ratio, Big(m.mulBy))
		}
	}

	if tick > 0 {
		ratio = new(big.Int).Quo(MaxUint256, ratio)
	}

	// back to Q96
	q, r := new(big.Int).QuoRem(ratio, q32, new(big.Int))
	if r.Sign() > 0 {
		return q.Add(q, one)
	}
	return q
}

func mulShift(val, mulBy *big.Int) *big.Int {
	p := new(big.Int).Mul(val, mulBy)
	return p.Rsh(p, 128) // arithmetic shift; val and mulBy are non-negative here
}

const (
	tickLowSubtrahend = "3402992956809132418596140100660247210"
	tickHighAddend    = "291339464771989622907027621153398088495"
	logSqrt10001Mul   = "255738958999603826347141"
)

// GetTickAtSqrtRatio returns the greatest tick t such that
// GetSqrtRatioAtTick(t) <= sqrtRatioX96.
func GetTickAtSqrtRatio(sqrtRatioX96 *big.Int) int {
	if sqrtRatioX96.Cmp(MinSqrtRatio) < 0 || sqrtRatioX96.Cmp(MaxSqrtRatio) >= 0 {
		panic("mathx: sqrt ratio out of range")
	}

	sqrtRatioX128 := new(big.Int).Lsh(sqrtRatioX96, 32)
	msb := MostSignificantBit(sqrtRatioX128)

	var r *big.Int
	if msb >= 128 {
		r = new(big.Int).Rsh(sqrtRatioX128, uint(msb-127))
	} else {
		r = new(big.Int).Lsh(sqrtRatioX128, uint(127-msb))
	}

	log2 := new(big.Int).Lsh(big.NewInt(int64(msb-128)), 64)
	for i := 0; i < 14; i++ {
		r.Mul(r, r).Rsh(r, 127)
		f := new(big.Int).Rsh(r, 128)
		log2.Or(log2, new(big.Int).Lsh(f, uint(63-i)))
		r.Rsh(r, uint(f.Uint64()))
	}

	logSqrt10001 := new(big.Int).Mul(log2, Big(logSqrt10001Mul))

	tickLow := new(big.Int).Rsh(new(big.Int).Sub(logSqrt10001, Big(tickLowSubtrahend)), 128).Int64()
	tickHigh := new(big.Int).Rsh(new(big.Int).Add(logSqrt10001, Big(tickHighAddend)), 128).Int64()

	if tickLow == tickHigh {
		return int(tickLow)
	}
	if GetSqrtRatioAtTick(int(tickHigh)).Cmp(sqrtRatioX96) <= 0 {
		return int(tickHigh)
	}
	return int(tickLow)
}
