// Package entities holds the v4 domain objects: currencies, pool keys, pools,
// positions, routes and trades.
package entities

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// AddressZero is the zero address, which v4 also uses to denote native ETH.
const AddressZero = "0x0000000000000000000000000000000000000000"

// Currency is either native ETH or an ERC-20 token. v4 sorts native ETH before
// every token, which is why it has its own type rather than a zero address on a
// Token.
type Currency interface {
	// IsNative reports whether this is native ETH.
	IsNative() bool
	// Address is the on-chain address: the zero address for native ETH.
	Address() string
	// Symbol is the display symbol.
	Symbol() string
	// Decimals is the token's decimals.
	Decimals() uint8
}

// Token is an ERC-20 currency.
type Token struct {
	ChainID  uint64
	addr     string // lowercased 0x-prefixed
	symbol   string
	name     string
	decimals uint8
}

// NewToken constructs a token, validating the address and lowercasing it so
// comparisons are stable.
func NewToken(chainID uint64, address, symbol, name string, decimals uint8) (*Token, error) {
	addr, err := NormalizeAddress(address)
	if err != nil {
		return nil, err
	}
	return &Token{ChainID: chainID, addr: addr, symbol: symbol, name: name, decimals: decimals}, nil
}

// MustToken panics on invalid input; intended for package-level constants.
func MustToken(chainID uint64, address, symbol, name string, decimals uint8) *Token {
	t, err := NewToken(chainID, address, symbol, name, decimals)
	if err != nil {
		panic(err)
	}
	return t
}

func (t *Token) IsNative() bool  { return false }
func (t *Token) Address() string { return t.addr }
func (t *Token) Symbol() string  { return t.symbol }
func (t *Token) Name() string    { return t.name }
func (t *Token) Decimals() uint8 { return t.decimals }
func (t *Token) String() string  { return t.symbol }

// Equal reports whether two tokens are the same contract on the same chain.
func (t *Token) Equal(o Currency) bool {
	if o == nil || o.IsNative() {
		return false
	}
	return t.addr == o.Address()
}

// SortsBefore is the lexicographic address comparison v4 uses to order the two
// currencies of a pool.
func (t *Token) SortsBefore(o Currency) bool {
	if o.IsNative() {
		return false
	}
	return strings.Compare(t.addr, o.Address()) < 0
}

// Native is the native-currency type (ETH on mainnet, the chain's native asset
// elsewhere).
type Native struct {
	ChainID  uint64
	symbol   string
	name     string
	decimals uint8
}

// NewNative constructs the native currency for a chain.
func NewNative(chainID uint64, symbol, name string, decimals uint8) *Native {
	return &Native{ChainID: chainID, symbol: symbol, name: name, decimals: decimals}
}

// Ether is the canonical mainnet ETH currency.
var Ether = NewNative(1, "ETH", "Ether", 18)

func (n *Native) IsNative() bool  { return true }
func (n *Native) Address() string { return AddressZero }
func (n *Native) Symbol() string  { return n.symbol }
func (n *Native) Name() string    { return n.name }
func (n *Native) Decimals() uint8 { return n.decimals }
func (n *Native) String() string  { return n.symbol }

// Equal reports whether two currencies are the same native asset.
func (n *Native) Equal(o Currency) bool {
	return o != nil && o.IsNative() && o.Symbol() == n.symbol
}

// WrappedToken is the ERC-20 that wraps this native currency. v4 pool keys use
// the wrapped address, so callers that construct tokens for a native pool
// should use this.
func (n *Native) WrappedToken(weth string) (*Token, error) {
	return NewToken(n.ChainID, weth, "W"+n.symbol, "Wrapped "+n.name, n.decimals)
}

// NormalizeAddress lowercases and validates a 20-byte hex address.
func NormalizeAddress(s string) (string, error) {
	if !strings.HasPrefix(s, "0x") || len(s) != 42 {
		return "", fmt.Errorf("invalid address %q", s)
	}
	for _, r := range s[2:] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return "", fmt.Errorf("invalid address %q", s)
		}
	}
	return strings.ToLower(s), nil
}

// AddressToBig converts a normalized address to its integer value.
func AddressToBig(s string) (*big.Int, error) {
	n, ok := new(big.Int).SetString(strings.TrimPrefix(s, "0x"), 16)
	if !ok {
		return nil, errors.New("invalid hex address")
	}
	return n, nil
}
