// Package planner builds v4 action calldata: the (bytes actions, bytes[] params)
// bundle that the PoolManager's unlockCallback decodes, and the Universal
// Router's V4_SWAP command input.
package planner

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/JackCC703/uniswap-v4-sdk-go/abi"
	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
)

// Action is a v4 action byte.
type Action uint8

// Action opcodes, matching @uniswap/v4-sdk's Actions enum.
const (
	IncreaseLiquidity Action = 0x00
	DecreaseLiquidity Action = 0x01
	MintPosition      Action = 0x02
	BurnPosition      Action = 0x03

	SwapExactInSingle  Action = 0x06
	SwapExactIn        Action = 0x07
	SwapExactOutSingle Action = 0x08
	SwapExactOut       Action = 0x09

	Settle      Action = 0x0b
	SettleAll   Action = 0x0c
	SettlePair  Action = 0x0d
	Take        Action = 0x0e
	TakeAll     Action = 0x0f
	TakePortion Action = 0x10
	TakePair    Action = 0x11

	CloseCurrency Action = 0x12
	Sweep         Action = 0x14
	Unwrap        Action = 0x16
)

// URVersion selects the swap-action ABI version. V2.1.1 and later add the
// minHopPriceX36 field to swap structs, so the encoding differs.
type URVersion string

// Universal Router versions understood by the SDK.
const (
	V2_0   URVersion = "2.0"
	V2_1_1 URVersion = "2.1.1"
	V2_1_2 URVersion = "2.1.2"
	V2_2_0 URVersion = "2.2.0"
)

const (
	poolKeyStruct = entities.POOL_KEY_STRUCT
	pathKeyStruct = "(address intermediateCurrency,uint256 fee,int24 tickSpacing,address hooks,bytes hookData)"

	swapExactInSingleStructV20  = "(" + poolKeyStruct + " poolKey,bool zeroForOne,uint128 amountIn,uint128 amountOutMinimum,bytes hookData)"
	swapExactInStructV20        = "(address currencyIn," + pathKeyStruct + "[] path,uint128 amountIn,uint128 amountOutMinimum)"
	swapExactOutSingleStructV20 = "(" + poolKeyStruct + " poolKey,bool zeroForOne,uint128 amountOut,uint128 amountInMaximum,bytes hookData)"
	swapExactOutStructV20       = "(address currencyOut," + pathKeyStruct + "[] path,uint128 amountOut,uint128 amountInMaximum)"

	swapExactInSingleStructV211  = "(" + poolKeyStruct + " poolKey,bool zeroForOne,uint128 amountIn,uint128 amountOutMinimum,uint256 minHopPriceX36,bytes hookData)"
	swapExactInStructV211        = "(address currencyIn," + pathKeyStruct + "[] path,uint256[] minHopPriceX36,uint128 amountIn,uint128 amountOutMinimum)"
	swapExactOutSingleStructV211 = "(" + poolKeyStruct + " poolKey,bool zeroForOne,uint128 amountOut,uint128 amountInMaximum,uint256 minHopPriceX36,bytes hookData)"
	swapExactOutStructV211       = "(address currencyOut," + pathKeyStruct + "[] path,uint256[] minHopPriceX36,uint128 amountOut,uint128 amountInMaximum)"
)

// PathKey is one hop of a multi-pool route.
type PathKey struct {
	IntermediateCurrency string
	Fee                  uint32
	TickSpacing          int32
	Hooks                string
	HookData             []byte
}

// SwapExactInSingle is the struct the SWAP_EXACT_IN_SINGLE action takes.
type SwapExactInSingleParams struct {
	PoolKey          entities.PoolKey
	ZeroForOne       bool
	AmountIn         *big.Int
	AmountOutMinimum *big.Int
	MinHopPriceX36   *big.Int // only encoded for UR >= 2.1.1
	HookData         []byte
}

// SwapExactIn is the struct for SWAP_EXACT_IN.
type SwapExactInParams struct {
	CurrencyIn       string
	Path             []PathKey
	MinHopPriceX36   []*big.Int // only encoded for UR >= 2.1.1
	AmountIn         *big.Int
	AmountOutMinimum *big.Int
}

// SwapExactOutSingle is the struct for SWAP_EXACT_OUT_SINGLE.
type SwapExactOutSingleParams struct {
	PoolKey         entities.PoolKey
	ZeroForOne      bool
	AmountOut       *big.Int
	AmountInMaximum *big.Int
	MinHopPriceX36  *big.Int
	HookData        []byte
}

// SwapExactOut is the struct for SWAP_EXACT_OUT.
type SwapExactOutParams struct {
	CurrencyOut     string
	Path            []PathKey
	MinHopPriceX36  []*big.Int
	AmountOut       *big.Int
	AmountInMaximum *big.Int
}

// AtLeastV211 reports whether the router version encodes minHopPriceX36.
func AtLeastV211(v URVersion) bool {
	switch v {
	case V2_1_1, V2_1_2, V2_2_0:
		return true
	}
	return false
}

func (a Action) name() string {
	switch a {
	case IncreaseLiquidity:
		return "INCREASE_LIQUIDITY"
	case DecreaseLiquidity:
		return "DECREASE_LIQUIDITY"
	case MintPosition:
		return "MINT_POSITION"
	case BurnPosition:
		return "BURN_POSITION"
	case SwapExactInSingle:
		return "SWAP_EXACT_IN_SINGLE"
	case SwapExactIn:
		return "SWAP_EXACT_IN"
	case SwapExactOutSingle:
		return "SWAP_EXACT_OUT_SINGLE"
	case SwapExactOut:
		return "SWAP_EXACT_OUT"
	case Settle:
		return "SETTLE"
	case SettleAll:
		return "SETTLE_ALL"
	case SettlePair:
		return "SETTLE_PAIR"
	case Take:
		return "TAKE"
	case TakeAll:
		return "TAKE_ALL"
	case TakePortion:
		return "TAKE_PORTION"
	case TakePair:
		return "TAKE_PAIR"
	case CloseCurrency:
		return "CLOSE_CURRENCY"
	case Sweep:
		return "SWEEP"
	case Unwrap:
		return "UNWRAP"
	}
	return fmt.Sprintf("UNKNOWN_0x%02x", uint8(a))
}

// ActionName returns the canonical name of an action byte.
func ActionName(a Action) string { return a.name() }

// abiTypes returns the parameter types for an action at a router version.
func abiTypes(a Action, v URVersion) ([]string, error) {
	modern := AtLeastV211(v)
	switch a {
	case IncreaseLiquidity:
		return []string{"uint256", "uint256", "uint128", "uint128", "bytes"}, nil
	case DecreaseLiquidity:
		return []string{"uint256", "uint256", "uint128", "uint128", "bytes"}, nil
	case MintPosition:
		return []string{poolKeyStruct, "int24", "int24", "uint256", "uint128", "uint128", "address", "bytes"}, nil
	case BurnPosition:
		return []string{"uint256", "uint128", "uint128", "bytes"}, nil
	case SwapExactInSingle:
		if modern {
			return []string{swapExactInSingleStructV211}, nil
		}
		return []string{swapExactInSingleStructV20}, nil
	case SwapExactIn:
		if modern {
			return []string{swapExactInStructV211}, nil
		}
		return []string{swapExactInStructV20}, nil
	case SwapExactOutSingle:
		if modern {
			return []string{swapExactOutSingleStructV211}, nil
		}
		return []string{swapExactOutSingleStructV20}, nil
	case SwapExactOut:
		if modern {
			return []string{swapExactOutStructV211}, nil
		}
		return []string{swapExactOutStructV20}, nil
	case Settle:
		return []string{"address", "uint256", "bool"}, nil
	case SettleAll:
		return []string{"address", "uint256"}, nil
	case SettlePair:
		return []string{"address", "address"}, nil
	case Take:
		return []string{"address", "address", "uint256"}, nil
	case TakeAll:
		return []string{"address", "uint256"}, nil
	case TakePortion:
		return []string{"address", "address", "uint256"}, nil
	case TakePair:
		return []string{"address", "address", "address"}, nil
	case CloseCurrency:
		return []string{"address"}, nil
	case Sweep:
		return []string{"address", "address"}, nil
	case Unwrap:
		return []string{"uint256"}, nil
	}
	return nil, fmt.Errorf("planner: unsupported action 0x%02x", uint8(a))
}

// Param is one encoded action parameter, kept alongside the raw bytes so
// callers can inspect or re-encode a plan.
type Param struct {
	Name  string
	Type  string
	Bytes []byte
}

// Entry is a single action plus its encoded parameters.
type Entry struct {
	Action Action
	Param  Param
}

// Plan is an ordered list of v4 actions.
type Plan struct {
	entries []Entry
	version URVersion
}

// NewPlan returns an empty plan for a router version.
func NewPlan(v URVersion) *Plan { return &Plan{version: v} }

// Version returns the router version the plan targets.
func (p *Plan) Version() URVersion { return p.version }

// Entries returns the plan's actions in order.
func (p *Plan) Entries() []Entry { return append([]Entry(nil), p.entries...) }

// AppendEncoded appends an action whose parameter bytes are already encoded.
// It exists so callers (and the vector tests) can rebuild a plan from existing
// calldata without re-encoding, exactly as a decoder would.
func (p *Plan) AppendEncoded(a Action, param []byte) error {
	if _, err := abiTypes(a, p.version); err != nil {
		return err
	}
	p.entries = append(p.entries, Entry{Action: a, Param: Param{Bytes: param}})
	return nil
}

// SetVersion changes the ABI version used for any further actions.
func (p *Plan) SetVersion(v URVersion) { p.version = v }

// add encodes parameters against the action's own type list and appends them.
func (p *Plan) add(a Action, name string, values ...any) error {
	types, err := abiTypes(a, p.version)
	if err != nil {
		return err
	}
	b, err := abi.EncodeString(types, values)
	if err != nil {
		// A struct parameter is encoded as a single tuple value, so wrap the
		// field list the caller supplied.
		if len(types) == 1 && strings.HasPrefix(types[0], "(") {
			b, err = abi.EncodeString(types, []any{values})
		}
		if err != nil {
			return err
		}
	}
	p.entries = append(p.entries, Entry{Action: a, Param: Param{Name: name, Type: types[0], Bytes: b}})
	return nil
}

// Actions returns the action bytes as a hex-free byte slice.
func (p *Plan) Actions() []byte {
	out := make([]byte, len(p.entries))
	for i, e := range p.entries {
		out[i] = byte(e.Action)
	}
	return out
}

// ActionsHex returns the action bytes 0x-prefixed.
func (p *Plan) ActionsHex() string { return "0x" + hexOf(p.Actions()) }

// Params returns the encoded parameter blobs.
func (p *Plan) Params() [][]byte {
	out := make([][]byte, len(p.entries))
	for i, e := range p.entries {
		out[i] = e.Param.Bytes
	}
	return out
}

// ParamsHex returns the parameter blobs 0x-prefixed.
func (p *Plan) ParamsHex() []string {
	out := make([]string, len(p.entries))
	for i, e := range p.entries {
		out[i] = "0x" + hexOf(e.Param.Bytes)
	}
	return out
}

// Encode returns abi.encode(bytes actions, bytes[] params), the calldata the
// PoolManager unlockCallback expects and the V4_SWAP router command carries.
func (p *Plan) Encode() []byte {
	anyParams := make([]any, len(p.entries))
	for i, e := range p.entries {
		anyParams[i] = e.Param.Bytes
	}
	types := []abi.Type{abi.MustParse("bytes"), abi.MustParse("bytes[]")}
	out, err := abi.Encode(types, []any{p.Actions(), anyParams})
	if err != nil {
		// Only reachable if this file builds an invalid type list.
		panic(err)
	}
	return out
}

// EncodeHex returns the finalized calldata 0x-prefixed.
func (p *Plan) EncodeHex() string { return "0x" + hexOf(p.Encode()) }

// AddSettle adds SETTLE. A nil amount encodes the full open delta (0), which is
// what the reference SDK does when no amount is supplied.
func (p *Plan) AddSettle(currency string, payerIsUser bool, amount *big.Int) error {
	if amount == nil {
		amount = big.NewInt(0)
	}
	return p.add(Settle, "currency", addrValue(currency), amount, payerIsUser)
}

// AddSettleAll adds SETTLE_ALL.
func (p *Plan) AddSettleAll(currency string, maxAmount *big.Int) error {
	return p.add(SettleAll, "currency", addrValue(currency), maxAmount)
}

// AddSettlePair adds SETTLE_PAIR.
func (p *Plan) AddSettlePair(currency0, currency1 string) error {
	return p.add(SettlePair, "currency0", addrValue(currency0), addrValue(currency1))
}

// AddTake adds TAKE. A nil amount encodes the full open delta.
func (p *Plan) AddTake(currency, recipient string, amount *big.Int) error {
	if amount == nil {
		amount = big.NewInt(0)
	}
	return p.add(Take, "currency", addrValue(currency), addrValue(recipient), amount)
}

// AddTakeAll adds TAKE_ALL.
func (p *Plan) AddTakeAll(currency string, minAmount *big.Int) error {
	return p.add(TakeAll, "currency", addrValue(currency), minAmount)
}

// AddTakePortion adds TAKE_PORTION.
func (p *Plan) AddTakePortion(currency, recipient string, bips *big.Int) error {
	return p.add(TakePortion, "currency", addrValue(currency), addrValue(recipient), bips)
}

// AddTakePair adds TAKE_PAIR.
func (p *Plan) AddTakePair(currency0, currency1, recipient string) error {
	return p.add(TakePair, "currency0", addrValue(currency0), addrValue(currency1), addrValue(recipient))
}

// AddCloseCurrency adds CLOSE_CURRENCY.
func (p *Plan) AddCloseCurrency(currency string) error {
	return p.add(CloseCurrency, "currency", addrValue(currency))
}

// AddSweep adds SWEEP.
func (p *Plan) AddSweep(currency, recipient string) error {
	return p.add(Sweep, "currency", addrValue(currency), addrValue(recipient))
}

// AddUnwrap adds UNWRAP.
func (p *Plan) AddUnwrap(amount *big.Int) error { return p.add(Unwrap, "amount", amount) }

// AddSwapExactInSingle adds SWAP_EXACT_IN_SINGLE.
func (p *Plan) AddSwapExactInSingle(s SwapExactInSingleParams) error {
	vals := []any{s.PoolKey.Tuple(), s.ZeroForOne, s.AmountIn, s.AmountOutMinimum}
	if AtLeastV211(p.version) {
		vals = append(vals, orZero(s.MinHopPriceX36))
	}
	vals = append(vals, s.HookData)
	return p.add(SwapExactInSingle, "swap", vals...)
}

// AddSwapExactIn adds SWAP_EXACT_IN.
func (p *Plan) AddSwapExactIn(s SwapExactInParams) error {
	vals := []any{addrValue(s.CurrencyIn), pathTuples(s.Path)}
	if AtLeastV211(p.version) {
		vals = append(vals, bigSlice(s.MinHopPriceX36))
	}
	vals = append(vals, s.AmountIn, s.AmountOutMinimum)
	return p.add(SwapExactIn, "swap", vals...)
}

// AddSwapExactOutSingle adds SWAP_EXACT_OUT_SINGLE.
func (p *Plan) AddSwapExactOutSingle(s SwapExactOutSingleParams) error {
	vals := []any{s.PoolKey.Tuple(), s.ZeroForOne, s.AmountOut, s.AmountInMaximum}
	if AtLeastV211(p.version) {
		vals = append(vals, orZero(s.MinHopPriceX36))
	}
	vals = append(vals, s.HookData)
	return p.add(SwapExactOutSingle, "swap", vals...)
}

// AddSwapExactOut adds SWAP_EXACT_OUT.
func (p *Plan) AddSwapExactOut(s SwapExactOutParams) error {
	vals := []any{addrValue(s.CurrencyOut), pathTuples(s.Path)}
	if AtLeastV211(p.version) {
		vals = append(vals, bigSlice(s.MinHopPriceX36))
	}
	vals = append(vals, s.AmountOut, s.AmountInMaximum)
	return p.add(SwapExactOut, "swap", vals...)
}

// AddMintPosition adds MINT_POSITION.
func (p *Plan) AddMintPosition(key entities.PoolKey, tickLower, tickUpper int32, liquidity, amount0Max, amount1Max *big.Int, owner string, hookData []byte) error {
	return p.add(MintPosition, "poolKey", key.Tuple(),
		big.NewInt(int64(tickLower)), big.NewInt(int64(tickUpper)),
		liquidity, amount0Max, amount1Max, addrValue(owner), hookData)
}

// AddIncreaseLiquidity adds INCREASE_LIQUIDITY.
func (p *Plan) AddIncreaseLiquidity(tokenID, liquidity, amount0Max, amount1Max *big.Int, hookData []byte) error {
	return p.add(IncreaseLiquidity, "tokenId", tokenID, liquidity, amount0Max, amount1Max, hookData)
}

// AddDecreaseLiquidity adds DECREASE_LIQUIDITY.
func (p *Plan) AddDecreaseLiquidity(tokenID, liquidity, amount0Min, amount1Min *big.Int, hookData []byte) error {
	return p.add(DecreaseLiquidity, "tokenId", tokenID, liquidity, amount0Min, amount1Min, hookData)
}

// AddBurnPosition adds BURN_POSITION.
func (p *Plan) AddBurnPosition(tokenID, amount0Min, amount1Min *big.Int, hookData []byte) error {
	return p.add(BurnPosition, "tokenId", tokenID, amount0Min, amount1Min, hookData)
}

func pathTuples(path []PathKey) []any {
	out := make([]any, len(path))
	for i, k := range path {
		out[i] = []any{addrValue(k.IntermediateCurrency), new(big.Int).SetUint64(uint64(k.Fee)), big.NewInt(int64(k.TickSpacing)), addrValue(k.Hooks), k.HookData}
	}
	return out
}

func bigSlice(v []*big.Int) []any {
	out := make([]any, len(v))
	for i, x := range v {
		out[i] = orZero(x)
	}
	return out
}

func orZero(v *big.Int) *big.Int {
	if v == nil {
		return big.NewInt(0)
	}
	return v
}

func addrValue(addr string) *big.Int {
	n, err := entities.AddressToBig(strings.ToLower(addr))
	if err != nil {
		panic("planner: invalid address " + addr)
	}
	return n
}

const hexDigits = "0123456789abcdef"

func hexOf(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b) * 2)
	for _, x := range b {
		sb.WriteByte(hexDigits[x>>4])
		sb.WriteByte(hexDigits[x&0x0f])
	}
	return sb.String()
}
