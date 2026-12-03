package entities

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/JackCC703/uniswap-v4-sdk-go/abi"
	"golang.org/x/crypto/sha3"
)

// HookFlag is a bit index in a hook address encoding which callbacks it
// implements. The v4 PoolManager reverts at initialization if the address bits
// and the hook's declared permissions disagree, so callers previewing a
// deployment need this check.
type HookFlag int

// Hook flags, in address-bit order.
const (
	AfterRemoveLiquidityReturnsDelta HookFlag = iota
	AfterAddLiquidityReturnsDelta
	AfterSwapReturnsDelta
	BeforeSwapReturnsDelta
	AfterDonate
	BeforeDonate
	AfterSwap
	BeforeSwap
	AfterRemoveLiquidity
	BeforeRemoveLiquidity
	AfterAddLiquidity
	BeforeAddLiquidity
	AfterInitialize
	BeforeInitialize
	numHookFlags
)

// HookPermissions is the decoded permission set of a hook address.
type HookPermissions struct {
	BeforeInitialize                 bool
	AfterInitialize                  bool
	BeforeAddLiquidity               bool
	AfterAddLiquidity                bool
	BeforeRemoveLiquidity            bool
	AfterRemoveLiquidity             bool
	BeforeSwap                       bool
	AfterSwap                        bool
	BeforeDonate                     bool
	AfterDonate                      bool
	BeforeSwapReturnsDelta           bool
	AfterSwapReturnsDelta            bool
	AfterAddLiquidityReturnsDelta    bool
	AfterRemoveLiquidityReturnsDelta bool
}

// Has reports whether the flag is set.
func (p HookPermissions) Has(f HookFlag) bool {
	switch f {
	case BeforeInitialize:
		return p.BeforeInitialize
	case AfterInitialize:
		return p.AfterInitialize
	case BeforeAddLiquidity:
		return p.BeforeAddLiquidity
	case AfterAddLiquidity:
		return p.AfterAddLiquidity
	case BeforeRemoveLiquidity:
		return p.BeforeRemoveLiquidity
	case AfterRemoveLiquidity:
		return p.AfterRemoveLiquidity
	case BeforeSwap:
		return p.BeforeSwap
	case AfterSwap:
		return p.AfterSwap
	case BeforeDonate:
		return p.BeforeDonate
	case AfterDonate:
		return p.AfterDonate
	case BeforeSwapReturnsDelta:
		return p.BeforeSwapReturnsDelta
	case AfterSwapReturnsDelta:
		return p.AfterSwapReturnsDelta
	case AfterAddLiquidityReturnsDelta:
		return p.AfterAddLiquidityReturnsDelta
	case AfterRemoveLiquidityReturnsDelta:
		return p.AfterRemoveLiquidityReturnsDelta
	}
	return false
}

// HasSwapPermissions reports whether the hook runs on swaps, including delta
// returning callbacks which only take effect alongside before/afterSwap.
func (p HookPermissions) HasSwapPermissions() bool { return p.BeforeSwap || p.AfterSwap }

// HasLiquidityPermissions reports whether the hook runs on liquidity changes.
func (p HookPermissions) HasLiquidityPermissions() bool {
	return p.BeforeAddLiquidity || p.AfterAddLiquidity || p.BeforeRemoveLiquidity || p.AfterRemoveLiquidity
}

// HasDonatePermissions reports whether the hook runs on donations.
func (p HookPermissions) HasDonatePermissions() bool { return p.BeforeDonate || p.AfterDonate }

// HasInitializePermissions reports whether the hook runs on initialization.
func (p HookPermissions) HasInitializePermissions() bool {
	return p.BeforeInitialize || p.AfterInitialize
}

// Permissions decodes the callback flags carried in the low 14 bits of a hook
// address, mirroring @uniswap/v4-sdk's Hook.permissions.
func Permissions(hook string) (HookPermissions, error) {
	addr, err := NormalizeAddress(hook)
	if err != nil {
		return HookPermissions{}, err
	}
	n, ok := new(big.Int).SetString(addr[2:], 16)
	if !ok {
		return HookPermissions{}, fmt.Errorf("invalid hook address %q", hook)
	}
	has := func(f HookFlag) bool { return n.Bit(int(f)) == 1 }
	return HookPermissions{
		BeforeInitialize:                 has(BeforeInitialize),
		AfterInitialize:                  has(AfterInitialize),
		BeforeAddLiquidity:               has(BeforeAddLiquidity),
		AfterAddLiquidity:                has(AfterAddLiquidity),
		BeforeRemoveLiquidity:            has(BeforeRemoveLiquidity),
		AfterRemoveLiquidity:             has(AfterRemoveLiquidity),
		BeforeSwap:                       has(BeforeSwap),
		AfterSwap:                        has(AfterSwap),
		BeforeDonate:                     has(BeforeDonate),
		AfterDonate:                      has(AfterDonate),
		BeforeSwapReturnsDelta:           has(BeforeSwapReturnsDelta),
		AfterSwapReturnsDelta:            has(AfterSwapReturnsDelta),
		AfterAddLiquidityReturnsDelta:    has(AfterAddLiquidityReturnsDelta),
		AfterRemoveLiquidityReturnsDelta: has(AfterRemoveLiquidityReturnsDelta),
	}, nil
}

// PermissionBits returns the low 14 address bits implied by a permission set,
// i.e. the value a CREATE2 salt must produce for the hook to deploy.
func (p HookPermissions) PermissionBits() *big.Int {
	n := new(big.Int)
	set := func(f HookFlag, on bool) {
		if on {
			n.SetBit(n, int(f), 1)
		}
	}
	set(BeforeInitialize, p.BeforeInitialize)
	set(AfterInitialize, p.AfterInitialize)
	set(BeforeAddLiquidity, p.BeforeAddLiquidity)
	set(AfterAddLiquidity, p.AfterAddLiquidity)
	set(BeforeRemoveLiquidity, p.BeforeRemoveLiquidity)
	set(AfterRemoveLiquidity, p.AfterRemoveLiquidity)
	set(BeforeSwap, p.BeforeSwap)
	set(AfterSwap, p.AfterSwap)
	set(BeforeDonate, p.BeforeDonate)
	set(AfterDonate, p.AfterDonate)
	set(BeforeSwapReturnsDelta, p.BeforeSwapReturnsDelta)
	set(AfterSwapReturnsDelta, p.AfterSwapReturnsDelta)
	set(AfterAddLiquidityReturnsDelta, p.AfterAddLiquidityReturnsDelta)
	set(AfterRemoveLiquidityReturnsDelta, p.AfterRemoveLiquidityReturnsDelta)
	return n
}

// POOL_KEY_STRUCT is the ABI type of PoolKey, shared by the planner and the
// router encoder.
const POOL_KEY_STRUCT = "(address currency0,address currency1,uint24 fee,int24 tickSpacing,address hooks)"

// PoolKey identifies a v4 pool.
type PoolKey struct {
	Currency0   string
	Currency1   string
	Fee         uint32
	TickSpacing int32
	Hooks       string
}

// NewPoolKey orders the currencies the way v4 requires (native first, then by
// address) and validates the hook address.
func NewPoolKey(a, b Currency, fee uint32, tickSpacing int32, hooks string) (PoolKey, error) {
	h, err := NormalizeAddress(hooks)
	if err != nil {
		return PoolKey{}, fmt.Errorf("invalid hook address: %w", err)
	}
	c0, c1 := a, b
	if !sortsBefore(a, b) {
		c0, c1 = b, a
	}
	return PoolKey{
		Currency0:   addressOf(c0),
		Currency1:   addressOf(c1),
		Fee:         fee,
		TickSpacing: tickSpacing,
		Hooks:       h,
	}, nil
}

// sortsBefore orders native ETH before every token, then compares addresses.
func sortsBefore(a, b Currency) bool {
	if a.IsNative() {
		return true
	}
	if b.IsNative() {
		return false
	}
	return strings.Compare(a.Address(), b.Address()) < 0
}

func addressOf(c Currency) string {
	if c.IsNative() {
		return AddressZero
	}
	return c.Address()
}

// ID is keccak256(abi.encode(poolKey)), the pool's identifier in the
// PoolManager.
func (k PoolKey) ID() (string, error) {
	enc, err := abi.EncodeString(
		[]string{"address", "address", "uint24", "int24", "address"},
		[]any{
			mustBig(k.Currency0), mustBig(k.Currency1),
			big.NewInt(int64(k.Fee)), big.NewInt(int64(k.TickSpacing)),
			mustBig(k.Hooks),
		},
	)
	if err != nil {
		return "", err
	}
	return Keccak256(enc), nil
}

// Tuple returns the PoolKey as ABI-encodable values in struct order.
func (k PoolKey) Tuple() []any {
	return []any{mustBig(k.Currency0), mustBig(k.Currency1), big.NewInt(int64(k.Fee)), big.NewInt(int64(k.TickSpacing)), mustBig(k.Hooks)}
}

func mustBig(addr string) *big.Int {
	n, err := AddressToBig(addr)
	if err != nil {
		panic(err)
	}
	return n
}

// Keccak256 returns the 0x-prefixed Keccak-256 hash of b.
func Keccak256(b []byte) string {
	h := sha3.NewLegacyKeccak256()
	h.Write(b)
	return "0x" + fmt.Sprintf("%x", h.Sum(nil))
}

// DynamicFeeFlag marks a pool whose fee is set by its hook.
const DynamicFeeFlag uint32 = 0x800000

// Pool is a v4 pool with its current state.
type Pool struct {
	Currency0    Currency
	Currency1    Currency
	Fee          uint32
	TickSpacing  int32
	Hooks        string
	SqrtRatioX96 *big.Int
	Liquidity    *big.Int
	TickCurrent  int
}

// NewPool constructs a pool, ordering currencies and computing the pool key.
func NewPool(a, b Currency, fee uint32, tickSpacing int32, hooks string, sqrtRatioX96, liquidity *big.Int, tickCurrent int) (*Pool, error) {
	key, err := NewPoolKey(a, b, fee, tickSpacing, hooks)
	if err != nil {
		return nil, err
	}
	c0, c1 := a, b
	if !sortsBefore(a, b) {
		c0, c1 = b, a
	}
	return &Pool{
		Currency0:    c0,
		Currency1:    c1,
		Fee:          fee,
		TickSpacing:  tickSpacing,
		Hooks:        key.Hooks,
		SqrtRatioX96: sqrtRatioX96,
		Liquidity:    liquidity,
		TickCurrent:  tickCurrent,
	}, nil
}

// Key returns the pool's PoolKey.
func (p *Pool) Key() PoolKey {
	return PoolKey{
		Currency0:   addressOf(p.Currency0),
		Currency1:   addressOf(p.Currency1),
		Fee:         p.Fee,
		TickSpacing: p.TickSpacing,
		Hooks:       p.Hooks,
	}
}

// ID returns the pool's PoolId.
func (p *Pool) ID() (string, error) { return p.Key().ID() }

// Involves reports whether c is one of the pool's currencies.
func (p *Pool) Involves(c Currency) bool {
	return currenciesEqual(p.Currency0, c) || currenciesEqual(p.Currency1, c)
}

func currenciesEqual(a, b Currency) bool {
	if a == nil || b == nil {
		return false
	}
	if a.IsNative() != b.IsNative() {
		return false
	}
	return a.Address() == b.Address()
}

// HooksPermissions decodes the hook address's callback flags.
func (p *Pool) HooksPermissions() (HookPermissions, error) { return Permissions(p.Hooks) }
