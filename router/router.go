// Package router encodes Universal Router commands and the final execute()
// calldata, mirroring @uniswap/universal-router-sdk's RoutePlanner.
package router

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/JackCC703/uniswap-v4-sdk-go/abi"
	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
	"github.com/JackCC703/uniswap-v4-sdk-go/planner"
)

// CommandType is a Universal Router command byte.
type CommandType uint8

// Command bytes used by v4 flows. The full router has more; these are the ones a
// v4 swap plan needs.
const (
	V3SwapExactIn  CommandType = 0x00
	V3SwapExactOut CommandType = 0x01
	Permit2Permit  CommandType = 0x0a
	WrapEth        CommandType = 0x0b
	UnwrapWeth     CommandType = 0x0c
	Sweep          CommandType = 0x04
	Transfer       CommandType = 0x05

	V4Swap                CommandType = 0x10
	V4PositionManagerCall CommandType = 0x14
	ExecuteSubPlan        CommandType = 0x21
)

// AllowRevertFlag marks a command as allowed to revert.
const AllowRevertFlag CommandType = 0x80

// RoutePlanner accumulates commands and their inputs.
type RoutePlanner struct {
	commands []byte
	inputs   [][]byte
}

// NewRoutePlanner returns an empty planner.
func NewRoutePlanner() *RoutePlanner { return &RoutePlanner{} }

// AddCommand appends a command with its already-encoded input.
func (r *RoutePlanner) AddCommand(t CommandType, input []byte, allowRevert bool) error {
	if allowRevert {
		if t != ExecuteSubPlan {
			return fmt.Errorf("router: command 0x%02x cannot be allowed to revert", uint8(t))
		}
		t |= AllowRevertFlag
	}
	r.commands = append(r.commands, byte(t))
	r.inputs = append(r.inputs, input)
	return nil
}

// AddV4Swap appends a V4_SWAP command whose input is a finalized v4 plan.
func (r *RoutePlanner) AddV4Swap(p *planner.Plan) error {
	return r.AddCommand(V4Swap, p.Encode(), false)
}

// AddUnwrapWeth appends an UNWRAP_WETH command (recipient, amountMin).
func (r *RoutePlanner) AddUnwrapWeth(recipient string, amountMin *big.Int) error {
	in, err := abi.EncodeString([]string{"address", "uint256"}, []any{mustAddr(recipient), amountMin})
	if err != nil {
		return err
	}
	return r.AddCommand(UnwrapWeth, in, false)
}

// AddSweep appends a SWEEP command (token, recipient, amountMin).
func (r *RoutePlanner) AddSweep(token, recipient string, amountMin *big.Int) error {
	in, err := abi.EncodeString([]string{"address", "address", "uint256"}, []any{mustAddr(token), mustAddr(recipient), amountMin})
	if err != nil {
		return err
	}
	return r.AddCommand(Sweep, in, false)
}

// AddWrapEth appends a WRAP_ETH command (recipient, amountMin).
func (r *RoutePlanner) AddWrapEth(recipient string, amountMin *big.Int) error {
	in, err := abi.EncodeString([]string{"address", "uint256"}, []any{mustAddr(recipient), amountMin})
	if err != nil {
		return err
	}
	return r.AddCommand(WrapEth, in, false)
}

// Commands returns the command byte string.
func (r *RoutePlanner) Commands() []byte { return append([]byte(nil), r.commands...) }

// CommandsHex returns the command bytes 0x-prefixed.
func (r *RoutePlanner) CommandsHex() string { return "0x" + hexOf(r.commands) }

// Inputs returns the command inputs in order.
func (r *RoutePlanner) Inputs() [][]byte { return append([][]byte(nil), r.inputs...) }

// InputsHex returns the inputs 0x-prefixed.
func (r *RoutePlanner) InputsHex() []string {
	out := make([]string, len(r.inputs))
	for i, in := range r.inputs {
		out[i] = "0x" + hexOf(in)
	}
	return out
}

// MethodParameters is the result of encoding a plan into a transaction.
type MethodParameters struct {
	// Calldata is the 0x-prefixed execute() calldata.
	Calldata string
	// Value is the 0x-prefixed msg.value to send, in wei.
	Value string
}

// Execute renders the planner as execute(bytes,bytes[],uint256) calldata.
// A nil deadline selects the two-argument overload execute(bytes,bytes[]).
func (r *RoutePlanner) Execute(deadline *big.Int) (MethodParameters, error) {
	params := []string{"bytes", "bytes[]"}
	values := []any{r.Commands(), inputsAsAny(r.inputs)}
	sig := "execute(bytes,bytes[])"
	if deadline != nil {
		params = append(params, "uint256")
		values = append(values, deadline)
		sig = "execute(bytes,bytes[],uint256)"
	}
	args, err := abi.EncodeString(params, values)
	if err != nil {
		return MethodParameters{}, err
	}
	selector := selectorOf(sig)
	calldata := append(selector, args...)
	return MethodParameters{Calldata: "0x" + hexOf(calldata), Value: "0x0"}, nil
}

// Selector returns the 4-byte selector of an execute overload, for callers that
// need to compare against on-chain dispatchers.
func Selector(sig string) []byte { return selectorOf(sig) }

// ExecuteSelector is the execute(bytes,bytes[],uint256) selector.
func ExecuteSelector() []byte { return selectorOf("execute(bytes,bytes[],uint256)") }

// ExecuteNoDeadlineSelector is the execute(bytes,bytes[]) selector.
func ExecuteNoDeadlineSelector() []byte { return selectorOf("execute(bytes,bytes[])") }

func selectorOf(sig string) []byte {
	h := entities.Keccak256([]byte(sig))
	raw := strings.TrimPrefix(h, "0x")
	out := make([]byte, 4)
	for i := 0; i < 4; i++ {
		var b byte
		fmt.Sscanf(raw[i*2:i*2+2], "%02x", &b)
		out[i] = b
	}
	return out
}

func inputsAsAny(in [][]byte) []any {
	out := make([]any, len(in))
	for i, b := range in {
		out[i] = b
	}
	return out
}

func mustAddr(a string) *big.Int {
	n, err := entities.AddressToBig(strings.ToLower(a))
	if err != nil {
		panic("router: invalid address " + a)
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
