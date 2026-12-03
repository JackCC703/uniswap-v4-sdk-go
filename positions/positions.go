// Package positions builds PositionManager transactions: liquidity actions for
// one v4 pool, encoded as the (bytes actions, bytes[] params) bundle that
// modifyLiquidities unlocks, plus the optional Permit2 batch permit.
//
//	pm := positions.NewClient(positions.MainnetPositionManager)
//	call, err := positions.BuildMint(positions.MintParams{
//		Position:  pos,
//		Recipient: owner,
//		Slippage:  big.NewRat(5, 1000),
//		Deadline:  big.NewInt(deadline),
//	})
//
// The builders produce calldata only; signing and sending stay with the caller.
package positions

import (
	"fmt"
	"math/big"
	"strings"

	"golang.org/x/crypto/sha3"

	"github.com/JackCC703/uniswap-v4-sdk-go/abi"
	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
	"github.com/JackCC703/uniswap-v4-sdk-go/planner"
)

// Contract addresses on Ethereum mainnet.
const (
	MainnetPositionManager = "0xbD216513d74C8cf14cf4747E6AaA6420FF64ee9e"
	MainnetPermit2         = "0x000000000022D473030F116dDEE9F6B43aC78BA3"
)

// MsgSender is the address the v4 actions use for "the caller": SETTLE_PAIR and
// TAKE_PAIR resolve it to msg.sender inside the PositionManager.
const MsgSender = "0x0000000000000000000000000000000000000001"

const (
	permitBatchSig     = "permitBatch(address,((address,uint160,uint48,uint48)[],address,uint256),bytes)"
	modifyLiquiditySig = "modifyLiquidities(bytes,uint256)"
	initializePoolSig  = "initializePool((address,address,uint24,int24,address),uint160)"
	multicallSig       = "multicall(bytes[])"
)

// CallParameters is the calldata and msg.value for one PositionManager call.
type CallParameters struct {
	// Calldata is 0x-prefixed.
	Calldata string
	// Value is the 0x-prefixed msg.value to send, in wei.
	Value string
}

// PermitDetails is one token allowance inside a Permit2 batch. Amount is
// uint160; Expiration and Nonce are uint48.
type PermitDetails struct {
	Token      string
	Amount     *big.Int
	Expiration *big.Int
	Nonce      *big.Int
}

// PermitBatch is a Permit2 AllowanceTransfer batch.
type PermitBatch struct {
	Details     []PermitDetails
	Spender     string
	SigDeadline *big.Int
}

// BatchPermit is a signed Permit2 batch, submitted through the PositionManager
// in the same transaction as the liquidity action.
type BatchPermit struct {
	Owner     string
	Batch     PermitBatch
	Signature []byte
}

// MintParams describes a MINT_POSITION call. The position supplies the pool,
// range and liquidity; slippage bounds the two maximum amounts.
type MintParams struct {
	Position  *entities.Position
	Recipient string
	Slippage  *big.Rat
	Deadline  *big.Int
	HookData  []byte
	// UseNative spends ETH for currency0 instead of the ERC-20. The pool must
	// have the native currency as currency0.
	UseNative bool
	// Permit is submitted before the mint, in the same multicall.
	Permit *BatchPermit
	// CreatePoolSqrtPriceX96 adds initializePool before the mint, for a pool
	// that does not exist yet.
	CreatePoolSqrtPriceX96 *big.Int
}

// IncreaseParams describes an INCREASE_LIQUIDITY call.
type IncreaseParams struct {
	Position  *entities.Position
	TokenID   *big.Int
	Slippage  *big.Rat
	Deadline  *big.Int
	HookData  []byte
	UseNative bool
	Permit    *BatchPermit
}

// DecreaseParams describes a DECREASE_LIQUIDITY call for part of a position.
type DecreaseParams struct {
	Position *entities.Position
	TokenID  *big.Int
	// Liquidity is the amount to remove; it must not exceed the position's.
	Liquidity *big.Int
	Slippage  *big.Rat
	Deadline  *big.Int
	HookData  []byte
}

// BurnParams describes a BURN_POSITION call that exits the whole position.
type BurnParams struct {
	Position *entities.Position
	TokenID  *big.Int
	Slippage *big.Rat
	Deadline *big.Int
	HookData []byte
}

// CollectParams describes collecting the fees accrued to a position: a zero
// decrease followed by TAKE_PAIR.
type CollectParams struct {
	Position  *entities.Position
	TokenID   *big.Int
	Recipient string
	Deadline  *big.Int
	HookData  []byte
}

// BuildMint encodes MINT_POSITION, settles both currencies and, for a native
// pool, sweeps the unspent ETH back to the caller. With a permit or an
// initializePool call it wraps the calls in multicall; otherwise it returns the
// modifyLiquidities calldata directly, as the reference SDK does.
func BuildMint(p MintParams) (CallParameters, error) {
	if err := checkPosition(p.Position); err != nil {
		return CallParameters{}, err
	}
	recipient, err := normalize(p.Recipient, "recipient")
	if err != nil {
		return CallParameters{}, err
	}
	if err := checkDeadline(p.Deadline); err != nil {
		return CallParameters{}, err
	}
	if p.UseNative && !p.Position.Pool.Currency0.IsNative() {
		return CallParameters{}, fmt.Errorf("positions: a native mint needs the native currency as currency0")
	}

	amount0Max, amount1Max := p.Position.MintAmountsWithSlippage(p.Slippage)

	plan := planner.NewPlan(planner.V2_2_0)
	if err := plan.AddMintPosition(p.Position.Pool.Key(), p.Position.TickLower, p.Position.TickUpper,
		p.Position.Liquidity, amount0Max, amount1Max, recipient, p.HookData); err != nil {
		return CallParameters{}, err
	}
	if err := plan.AddSettlePair(p.Position.Pool.Currency0.Address(), p.Position.Pool.Currency1.Address()); err != nil {
		return CallParameters{}, err
	}
	value := "0x0"
	if p.UseNative {
		if err := plan.AddSweep(p.Position.Pool.Currency0.Address(), MsgSender); err != nil {
			return CallParameters{}, err
		}
		value = quantity(amount0Max)
	}

	calls := make([][]byte, 0, 3)
	if p.CreatePoolSqrtPriceX96 != nil {
		in, err := abi.EncodeString(
			[]string{entities.POOL_KEY_STRUCT, "uint160"},
			[]any{p.Position.Pool.Key().Tuple(), p.CreatePoolSqrtPriceX96},
		)
		if err != nil {
			return CallParameters{}, err
		}
		calls = append(calls, functionCall(initializePoolSig, in))
	}
	if p.Permit != nil {
		in, err := encodePermitBatch(*p.Permit)
		if err != nil {
			return CallParameters{}, err
		}
		calls = append(calls, functionCall(permitBatchSig, in))
	}
	modify, err := encodeModifyLiquidities(plan, p.Deadline)
	if err != nil {
		return CallParameters{}, err
	}
	calls = append(calls, modify)
	return CallParameters{Calldata: finalize(calls), Value: value}, nil
}

// BuildIncrease encodes INCREASE_LIQUIDITY. CLOSE_CURRENCY is used instead of
// SETTLE_PAIR because accrued fees can make one side's delta positive, which
// SETTLE_PAIR would revert on.
func BuildIncrease(p IncreaseParams) (CallParameters, error) {
	if err := checkPosition(p.Position); err != nil {
		return CallParameters{}, err
	}
	if err := checkTokenID(p.TokenID); err != nil {
		return CallParameters{}, err
	}
	if err := checkDeadline(p.Deadline); err != nil {
		return CallParameters{}, err
	}
	if p.UseNative && !p.Position.Pool.Currency0.IsNative() {
		return CallParameters{}, fmt.Errorf("positions: a native increase needs the native currency as currency0")
	}

	amount0Max, amount1Max := p.Position.MintAmountsWithSlippage(p.Slippage)
	plan := planner.NewPlan(planner.V2_2_0)
	if err := plan.AddIncreaseLiquidity(p.TokenID, p.Position.Liquidity, amount0Max, amount1Max, p.HookData); err != nil {
		return CallParameters{}, err
	}
	if err := plan.AddCloseCurrency(p.Position.Pool.Currency0.Address()); err != nil {
		return CallParameters{}, err
	}
	if err := plan.AddCloseCurrency(p.Position.Pool.Currency1.Address()); err != nil {
		return CallParameters{}, err
	}
	value := "0x0"
	if p.UseNative {
		if err := plan.AddSweep(p.Position.Pool.Currency0.Address(), MsgSender); err != nil {
			return CallParameters{}, err
		}
		value = quantity(amount0Max)
	}

	calls := make([][]byte, 0, 2)
	if p.Permit != nil {
		in, err := encodePermitBatch(*p.Permit)
		if err != nil {
			return CallParameters{}, err
		}
		calls = append(calls, functionCall(permitBatchSig, in))
	}
	modify, err := encodeModifyLiquidities(plan, p.Deadline)
	if err != nil {
		return CallParameters{}, err
	}
	calls = append(calls, modify)
	return CallParameters{Calldata: finalize(calls), Value: value}, nil
}

// BuildDecrease encodes DECREASE_LIQUIDITY for part of a position, then takes
// both currencies to the caller.
func BuildDecrease(p DecreaseParams) (CallParameters, error) {
	if err := checkPosition(p.Position); err != nil {
		return CallParameters{}, err
	}
	if err := checkTokenID(p.TokenID); err != nil {
		return CallParameters{}, err
	}
	if err := checkDeadline(p.Deadline); err != nil {
		return CallParameters{}, err
	}
	if p.Liquidity == nil || p.Liquidity.Sign() <= 0 {
		return CallParameters{}, fmt.Errorf("positions: decrease liquidity must be positive")
	}
	if p.Liquidity.Cmp(p.Position.Liquidity) > 0 {
		return CallParameters{}, fmt.Errorf("positions: decrease liquidity exceeds the position")
	}
	partial, err := entities.NewPosition(p.Position.Pool, p.Position.TickLower, p.Position.TickUpper, p.Liquidity)
	if err != nil {
		return CallParameters{}, err
	}
	amount0Min, amount1Min := partial.BurnAmountsWithSlippage(p.Slippage)

	plan := planner.NewPlan(planner.V2_2_0)
	if err := plan.AddDecreaseLiquidity(p.TokenID, p.Liquidity, amount0Min, amount1Min, p.HookData); err != nil {
		return CallParameters{}, err
	}
	if err := plan.AddTakePair(p.Position.Pool.Currency0.Address(), p.Position.Pool.Currency1.Address(), MsgSender); err != nil {
		return CallParameters{}, err
	}
	modify, err := encodeModifyLiquidities(plan, p.Deadline)
	if err != nil {
		return CallParameters{}, err
	}
	return CallParameters{Calldata: finalize([][]byte{modify}), Value: "0x0"}, nil
}

// BuildBurn encodes BURN_POSITION, which exits all liquidity, then takes both
// currencies to the caller.
func BuildBurn(p BurnParams) (CallParameters, error) {
	if err := checkPosition(p.Position); err != nil {
		return CallParameters{}, err
	}
	if err := checkTokenID(p.TokenID); err != nil {
		return CallParameters{}, err
	}
	if err := checkDeadline(p.Deadline); err != nil {
		return CallParameters{}, err
	}
	amount0Min, amount1Min := p.Position.BurnAmountsWithSlippage(p.Slippage)

	plan := planner.NewPlan(planner.V2_2_0)
	if err := plan.AddBurnPosition(p.TokenID, amount0Min, amount1Min, p.HookData); err != nil {
		return CallParameters{}, err
	}
	if err := plan.AddTakePair(p.Position.Pool.Currency0.Address(), p.Position.Pool.Currency1.Address(), MsgSender); err != nil {
		return CallParameters{}, err
	}
	modify, err := encodeModifyLiquidities(plan, p.Deadline)
	if err != nil {
		return CallParameters{}, err
	}
	return CallParameters{Calldata: finalize([][]byte{modify}), Value: "0x0"}, nil
}

// BuildCollect encodes collecting the fees accrued to a position: a
// DECREASE_LIQUIDITY of zero, then TAKE_PAIR to the recipient.
func BuildCollect(p CollectParams) (CallParameters, error) {
	if err := checkPosition(p.Position); err != nil {
		return CallParameters{}, err
	}
	if err := checkTokenID(p.TokenID); err != nil {
		return CallParameters{}, err
	}
	if err := checkDeadline(p.Deadline); err != nil {
		return CallParameters{}, err
	}
	recipient, err := normalize(p.Recipient, "recipient")
	if err != nil {
		return CallParameters{}, err
	}

	plan := planner.NewPlan(planner.V2_2_0)
	if err := plan.AddDecreaseLiquidity(p.TokenID, big.NewInt(0), big.NewInt(0), big.NewInt(0), p.HookData); err != nil {
		return CallParameters{}, err
	}
	if err := plan.AddTakePair(p.Position.Pool.Currency0.Address(), p.Position.Pool.Currency1.Address(), recipient); err != nil {
		return CallParameters{}, err
	}
	modify, err := encodeModifyLiquidities(plan, p.Deadline)
	if err != nil {
		return CallParameters{}, err
	}
	return CallParameters{Calldata: finalize([][]byte{modify}), Value: "0x0"}, nil
}

func encodeModifyLiquidities(plan *planner.Plan, deadline *big.Int) ([]byte, error) {
	in, err := abi.EncodeString([]string{"bytes", "uint256"}, []any{plan.Encode(), deadline})
	if err != nil {
		return nil, err
	}
	return functionCall(modifyLiquiditySig, in), nil
}

func encodePermitBatch(p BatchPermit) ([]byte, error) {
	owner, err := normalize(p.Owner, "permit owner")
	if err != nil {
		return nil, err
	}
	spender, err := normalize(p.Batch.Spender, "permit spender")
	if err != nil {
		return nil, err
	}
	if p.Batch.SigDeadline == nil {
		return nil, fmt.Errorf("positions: permit batch needs a signature deadline")
	}
	details := make([]any, len(p.Batch.Details))
	for i, d := range p.Batch.Details {
		token, err := normalize(d.Token, fmt.Sprintf("permit detail %d token", i))
		if err != nil {
			return nil, err
		}
		details[i] = []any{
			addrValue(token),
			orZero(d.Amount),
			orZero(d.Expiration),
			orZero(d.Nonce),
		}
	}
	return abi.EncodeString(
		[]string{"address", "((address,uint160,uint48,uint48)[],address,uint256)", "bytes"},
		[]any{addrValue(owner), []any{details, addrValue(spender), p.Batch.SigDeadline}, p.Signature},
	)
}

// finalize wraps several calls in multicall; one call is returned as-is, which
// is what the reference SDK's Multicall.encodeMulticall does.
func finalize(calls [][]byte) string {
	if len(calls) == 1 {
		return "0x" + hexOf(calls[0])
	}
	in, err := abi.EncodeString([]string{"bytes[]"}, []any{bytesSlice(calls)})
	if err != nil {
		panic("positions: multicall encoding: " + err.Error())
	}
	return "0x" + hexOf(functionCall(multicallSig, in))
}

func functionCall(signature string, args []byte) []byte {
	return append(selectorOf(signature), args...)
}

func selectorOf(signature string) []byte {
	h := sha3.NewLegacyKeccak256()
	h.Write([]byte(signature))
	return h.Sum(nil)[:4]
}

func checkPosition(p *entities.Position) error {
	if p == nil || p.Pool == nil {
		return fmt.Errorf("positions: position is required")
	}
	if p.Liquidity == nil || p.Liquidity.Sign() <= 0 {
		return fmt.Errorf("positions: position liquidity must be positive")
	}
	return nil
}

func checkTokenID(id *big.Int) error {
	if id == nil || id.Sign() < 0 {
		return fmt.Errorf("positions: token id is required")
	}
	return nil
}

func checkDeadline(d *big.Int) error {
	if d == nil || d.Sign() <= 0 {
		return fmt.Errorf("positions: deadline is required")
	}
	return nil
}

func normalize(addr, what string) (string, error) {
	if _, err := entities.NormalizeAddress(addr); err != nil {
		return "", fmt.Errorf("positions: %s: %w", what, err)
	}
	return strings.ToLower(addr), nil
}

func addrValue(addr string) *big.Int {
	n, err := entities.AddressToBig(addr)
	if err != nil {
		panic("positions: invalid address " + addr)
	}
	return n
}

func bytesSlice(calls [][]byte) []any {
	out := make([]any, len(calls))
	for i, c := range calls {
		out[i] = c
	}
	return out
}

func orZero(v *big.Int) *big.Int {
	if v == nil {
		return big.NewInt(0)
	}
	return v
}

func quantity(v *big.Int) string {
	if v == nil || v.Sign() == 0 {
		return "0x0"
	}
	return "0x" + v.Text(16)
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
