// Package abi is a minimal, dependency-free ABI encoder covering exactly the
// types the Uniswap v4 SDK encodes: addresses, integers, bools, bytes, and
// structs/tuples/dynamic arrays of those.
//
// It exists so the SDK has no external dependencies and so that encoding is
// byte-for-byte comparable with ethers' defaultAbiCoder, which is what the
// differential test vectors check.
package abi

import (
	"fmt"
	"math/big"
	"strings"
)

// Type is a parsed ABI type.
type Type struct {
	// Base is the elementary type name: "address", "uint", "int", "bool",
	// "bytes", "bytesN", or "" for a tuple.
	Base string
	// Bits is the width for uint/int, or the length for bytesN.
	Bits int
	// Tuple holds the component types when Base is "".
	Tuple []Type
	// ArrayLen is -1 for dynamic arrays and 0 for non-arrays.
	ArrayArr bool
	ArrayLen int
}

// IsDynamic reports whether a value of this type is encoded with an offset.
func (t Type) IsDynamic() bool {
	if t.ArrayLen == -1 {
		return true
	}
	if t.ArrayLen > 0 {
		for _, c := range t.Tuple {
			if c.IsDynamic() {
				return true
			}
		}
		return false
	}
	switch t.Base {
	case "string":
		return true
	case "bytes":
		return t.Bits == 0
	case "":
		for _, c := range t.Tuple {
			if c.IsDynamic() {
				return true
			}
		}
		return false
	}
	return false
}

// Parse parses an ABI type string such as
// "(address currency0,address currency1,uint24 fee,int24 tickSpacing,address hooks)".
//
// Field names are accepted and ignored, and array suffixes survive them:
// "(address a,uint256 b)[] path" is a dynamic array of two-member tuples, not a
// tuple with a stray field name.
func Parse(s string) (Type, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Type{}, fmt.Errorf("abi: empty type")
	}

	core, rest, err := splitTypeSuffix(s)
	if err != nil {
		return Type{}, err
	}
	t, err := parseCore(core)
	if err != nil {
		return Type{}, err
	}
	return applySuffix(t, rest)
}

// splitTypeSuffix separates the type itself from an array suffix and/or field
// name: "(a,b)[] path" -> core "(a,b)", rest "[] path".
func splitTypeSuffix(s string) (core, rest string, err error) {
	if strings.HasPrefix(s, "(") {
		depth, end := 0, -1
		for i, r := range s {
			switch r {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					end = i
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 {
			return "", "", fmt.Errorf("abi: unterminated tuple %q", s)
		}
		return s[:end+1], s[end+1:], nil
	}
	if i := strings.IndexByte(s, '['); i >= 0 {
		return s[:i], s[i:], nil
	}
	if i := strings.IndexByte(s, ' '); i >= 0 {
		return s[:i], s[i+1:], nil
	}
	return s, "", nil
}

// applySuffix wraps a type in the array suffix at the start of rest, ignoring a
// trailing field name.
func applySuffix(t Type, rest string) (Type, error) {
	rest = strings.TrimSpace(rest)
	// A field name may follow the suffix, as in "[] path".
	if i := strings.IndexByte(rest, ' '); i >= 0 {
		name := strings.TrimSpace(rest[i+1:])
		if name == "" || strings.ContainsAny(name, "()[]") {
			return Type{}, fmt.Errorf("abi: unexpected %q", rest)
		}
		rest = strings.TrimSpace(rest[:i])
	}
	if rest == "" || rest[0] != '[' {
		// Nothing left but a field name, which is ignored.
		return t, nil
	}
	if len(rest) < 2 || rest[0] != '[' || rest[len(rest)-1] != ']' {
		return Type{}, fmt.Errorf("abi: unexpected %q", rest)
	}
	body := rest[1 : len(rest)-1]
	if body == "" {
		return Type{Tuple: []Type{t}, ArrayLen: -1}, nil
	}
	var n int
	if _, err := fmt.Sscanf(body, "%d", &n); err != nil || n <= 0 {
		return Type{}, fmt.Errorf("abi: bad array length %q", body)
	}
	return Type{Tuple: []Type{t}, ArrayLen: n}, nil
}

// parseCore parses a type with no array suffix and no field name.
func parseCore(s string) (Type, error) {
	if strings.HasPrefix(s, "(") {
		if !strings.HasSuffix(s, ")") {
			return Type{}, fmt.Errorf("abi: unterminated tuple %q", s)
		}
		comps, err := splitTuple(s[1 : len(s)-1])
		if err != nil {
			return Type{}, err
		}
		out := Type{Tuple: make([]Type, 0, len(comps))}
		for _, c := range comps {
			ct, err := Parse(c)
			if err != nil {
				return Type{}, err
			}
			out.Tuple = append(out.Tuple, ct)
		}
		return out, nil
	}

	switch {
	case s == "address":
		return Type{Base: "address", Bits: 160}, nil
	case s == "bool":
		return Type{Base: "bool"}, nil
	case s == "string":
		return Type{Base: "string"}, nil
	case s == "bytes":
		return Type{Base: "bytes"}, nil
	case strings.HasPrefix(s, "bytes"):
		var n int
		if _, err := fmt.Sscanf(s, "bytes%d", &n); err != nil {
			return Type{}, fmt.Errorf("abi: bad fixed bytes %q", s)
		}
		return Type{Base: "bytes", Bits: n}, nil
	case strings.HasPrefix(s, "uint"):
		var n int
		if _, err := fmt.Sscanf(s, "uint%d", &n); err != nil {
			n = 256
		}
		return Type{Base: "uint", Bits: n}, nil
	case strings.HasPrefix(s, "int"):
		var n int
		if _, err := fmt.Sscanf(s, "int%d", &n); err != nil {
			n = 256
		}
		return Type{Base: "int", Bits: n}, nil
	}
	return Type{}, fmt.Errorf("abi: unsupported type %q", s)
}

func splitTuple(body string) ([]string, error) {
	var out []string
	depth, start := 0, 0
	for i, r := range body {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(body[start:i]))
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("abi: unbalanced tuple %q", body)
	}
	if tail := strings.TrimSpace(body[start:]); tail != "" {
		out = append(out, tail)
	}
	return out, nil
}

// MustParse is Parse for compile-time-known type strings.
func MustParse(s string) Type {
	t, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return t
}

// Encode encodes values against the given type list and returns the ABI
// encoding (without a function selector).
func Encode(types []Type, values []any) ([]byte, error) {
	if len(types) != len(values) {
		return nil, fmt.Errorf("abi: %d types for %d values", len(types), len(values))
	}
	var head, tail []byte
	// Offsets are measured from the start of the parameters block, i.e. past the
	// whole head, plus whatever tail has accumulated. A static tuple occupies
	// one word per member, not one word for the tuple, so the head size is the
	// sum of each type's head width.
	headSize := 32 * headWords(types)
	for i, t := range types {
		b, err := encodeValue(t, values[i])
		if err != nil {
			return nil, fmt.Errorf("abi: arg %d: %w", i, err)
		}
		if t.IsDynamic() {
			head = append(head, padLeft(new(big.Int).SetInt64(int64(headSize+len(tail))))...)
			tail = append(tail, b...)
			continue
		}
		head = append(head, b...)
	}
	return append(head, tail...), nil
}

// EncodeString is Encode over parsed type strings.
func EncodeString(types []string, values []any) ([]byte, error) {
	ts := make([]Type, len(types))
	for i, s := range types {
		t, err := Parse(s)
		if err != nil {
			return nil, err
		}
		ts[i] = t
	}
	return Encode(ts, values)
}

// headWords is the number of 32-byte words a type list occupies in an encoding
// head: one word per dynamic type (its offset pointer), and one word per member
// for a static tuple or a fixed-length array.
func headWords(types []Type) int {
	n := 0
	for _, t := range types {
		n += typeHeadWords(t)
	}
	return n
}

func typeHeadWords(t Type) int {
	if t.IsDynamic() {
		return 1
	}
	switch {
	case t.ArrayLen > 0:
		return t.ArrayLen * typeHeadWords(t.Tuple[0])
	case t.Base == "":
		return headWords(t.Tuple)
	}
	return 1
}

func encodeValue(t Type, v any) ([]byte, error) {
	switch {
	case t.ArrayLen == -1:
		items, ok := toSlice(v)
		if !ok {
			return nil, fmt.Errorf("abi: %T is not a slice for dynamic array", v)
		}
		var out []byte
		out = append(out, padLeft(big.NewInt(int64(len(items))))...)
		b, err := Encode(repeatType(t.Tuple[0], len(items)), items)
		if err != nil {
			return nil, err
		}
		return append(out, b...), nil
	case t.ArrayLen > 0:
		items, ok := toSlice(v)
		if !ok || len(items) != t.ArrayLen {
			return nil, fmt.Errorf("abi: expected %d elements", t.ArrayLen)
		}
		return Encode(repeatType(t.Tuple[0], t.ArrayLen), items)
	case t.Base == "":
		items, ok := toSlice(v)
		if !ok {
			return nil, fmt.Errorf("abi: %T is not a slice for tuple", v)
		}
		return Encode(t.Tuple, items)
	case t.Base == "bytes":
		b, ok := v.([]byte)
		if !ok {
			return nil, fmt.Errorf("abi: %T is not []byte", v)
		}
		if t.Bits > 0 {
			if len(b) != t.Bits {
				return nil, fmt.Errorf("abi: bytes%d needs %d bytes, got %d", t.Bits, t.Bits, len(b))
			}
			return padRight(b), nil
		}
		out := padLeft(big.NewInt(int64(len(b))))
		return append(out, padRight(b)...), nil
	case t.Base == "string":
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("abi: %T is not string", v)
		}
		out := padLeft(big.NewInt(int64(len(s))))
		return append(out, padRight([]byte(s))...), nil
	case t.Base == "address":
		n, ok := toBig(v)
		if !ok {
			return nil, fmt.Errorf("abi: %T is not an address", v)
		}
		return padLeft(n), nil
	case t.Base == "bool":
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("abi: %T is not bool", v)
		}
		if b {
			return padLeft(big.NewInt(1)), nil
		}
		return padLeft(big.NewInt(0)), nil
	case t.Base == "uint":
		n, ok := toBig(v)
		if !ok {
			return nil, fmt.Errorf("abi: %T is not an integer", v)
		}
		if n.Sign() < 0 {
			return nil, fmt.Errorf("abi: negative value for uint")
		}
		return padLeft(n), nil
	case t.Base == "int":
		n, ok := toBig(v)
		if !ok {
			return nil, fmt.Errorf("abi: %T is not an integer", v)
		}
		return padLeftSigned(n), nil
	}
	return nil, fmt.Errorf("abi: unsupported type %q", t.Base)
}

func repeatType(t Type, n int) []Type {
	out := make([]Type, n)
	for i := range out {
		out[i] = t
	}
	return out
}

func toSlice(v any) ([]any, bool) {
	if s, ok := v.([]any); ok {
		return s, true
	}
	return nil, false
}

func toBig(v any) (*big.Int, bool) {
	switch x := v.(type) {
	case *big.Int:
		return x, true
	case big.Int:
		return &x, true
	case int:
		return big.NewInt(int64(x)), true
	case int64:
		return big.NewInt(x), true
	case uint64:
		return new(big.Int).SetUint64(x), true
	}
	return nil, false
}

func padLeft(n *big.Int) []byte {
	out := make([]byte, 32)
	b := n.Bytes()
	copy(out[32-len(b):], b)
	return out
}

func padLeftSigned(n *big.Int) []byte {
	out := make([]byte, 32)
	if n.Sign() >= 0 {
		copy(out[32-len(n.Bytes()):], n.Bytes())
		return out
	}
	// two's complement of the absolute value over 256 bits
	abs := new(big.Int).Neg(n)
	copy(out[32-len(abs.Bytes()):], abs.Bytes())
	for i := range out {
		out[i] = ^out[i]
	}
	// add one
	for i := 31; i >= 0; i-- {
		out[i]++
		if out[i] != 0 {
			break
		}
	}
	return out
}

func padRight(b []byte) []byte {
	n := (len(b) + 31) / 32 * 32
	if n == len(b) && len(b)%32 == 0 {
		return b
	}
	out := make([]byte, n)
	copy(out, b)
	return out
}
