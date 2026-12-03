package abi

import (
	"encoding/hex"
	"math/big"
	"testing"
)

// These cases pin the head layout by hand. A static tuple occupies one word per
// member, so it moves the offset of every dynamic type after it; encoding it as
// a single word is the mistake the end-to-end fixture in testdata was added to
// catch, and this test catches it from the other side, without a fixture.

func encodeHex(t *testing.T, types []string, values ...any) string {
	t.Helper()
	b, err := EncodeString(types, values)
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

func TestStaticTupleCountsEveryMemberInHead(t *testing.T) {
	// head = uint256 + 4 tuple members + bytes offset = 6 words = 192 bytes.
	// The bytes offset must be 192, not 96: 96 is what the head would be if the
	// tuple were miscounted as one word.
	got := encodeHex(t, []string{"uint256", "(address,uint24,int24,address)", "bytes"},
		big.NewInt(1),
		[]any{big.NewInt(0xaa), big.NewInt(500), big.NewInt(-10), big.NewInt(0xbb)},
		[]byte{0x01},
	)
	want := "" +
		"0000000000000000000000000000000000000000000000000000000000000001" +
		"00000000000000000000000000000000000000000000000000000000000000aa" +
		"00000000000000000000000000000000000000000000000000000000000001f4" +
		"fffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff6" +
		"00000000000000000000000000000000000000000000000000000000000000bb" +
		"00000000000000000000000000000000000000000000000000000000000000c0" +
		"0000000000000000000000000000000000000000000000000000000000000001" +
		"0100000000000000000000000000000000000000000000000000000000000000"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestNestedStaticTuplesAddUp(t *testing.T) {
	// ( (uint256,uint256), address ) is static and three words wide, so the
	// bytes offset after it is 128.
	got := encodeHex(t, []string{"((uint256,uint256),address)", "bytes"},
		[]any{[]any{big.NewInt(1), big.NewInt(2)}, big.NewInt(0xcc)},
		[]byte{0x07},
	)
	want := "" +
		"0000000000000000000000000000000000000000000000000000000000000001" +
		"0000000000000000000000000000000000000000000000000000000000000002" +
		"00000000000000000000000000000000000000000000000000000000000000cc" +
		"0000000000000000000000000000000000000000000000000000000000000080" +
		"0000000000000000000000000000000000000000000000000000000000000001" +
		"0700000000000000000000000000000000000000000000000000000000000000"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestDynamicTupleOffsetsAreRelativeToTheirBlock(t *testing.T) {
	// The tuple is dynamic, so the top level holds only its offset (0x20). Inside
	// the tuple's own block the head is two words, so its bytes member is at 0x40
	// counted from the start of the tuple, not from the start of the encoding.
	got := encodeHex(t, []string{"(uint256,bytes)"},
		[]any{big.NewInt(9), []byte{0x09}},
	)
	want := "" +
		"0000000000000000000000000000000000000000000000000000000000000020" +
		"0000000000000000000000000000000000000000000000000000000000000009" +
		"0000000000000000000000000000000000000000000000000000000000000040" +
		"0000000000000000000000000000000000000000000000000000000000000001" +
		"0900000000000000000000000000000000000000000000000000000000000000"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestParseKeepsArraySuffixBeforeFieldName(t *testing.T) {
	// The suffix is what used to be dropped: "(...)[] path" parsed as a bare
	// tuple, so the encoder saw five members where the caller passed a slice.
	cases := []struct {
		in       string
		arrayLen int
		members  int
	}{
		{"(uint256,bytes)[] path", -1, 2},
		{"(uint256,bytes)[2] pair", 2, 2},
		{"uint256[] xs", -1, 0},
		{"uint256[3] xs", 3, 0},
		{"address to", 0, 0},
	}
	for _, c := range cases {
		got, err := Parse(c.in)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if got.ArrayLen != c.arrayLen {
			t.Errorf("%q: array len %d, want %d", c.in, got.ArrayLen, c.arrayLen)
		}
		if c.arrayLen != 0 && len(got.Tuple) != 1 {
			t.Errorf("%q: array element missing", c.in)
		}
		if c.arrayLen == 0 && len(got.Tuple) != c.members {
			t.Errorf("%q: %d members, want %d", c.in, len(got.Tuple), c.members)
		}
		if c.arrayLen != 0 && len(got.Tuple[0].Tuple) != c.members {
			t.Errorf("%q: %d element members, want %d", c.in, len(got.Tuple[0].Tuple), c.members)
		}
	}
}

func TestEncodeFixedArrayOfTuples(t *testing.T) {
	// A fixed array of static tuples is inline: two pairs, four words, no head
	// entries and no length prefix.
	got := encodeHex(t, []string{"(uint256,uint256)[2] pair"},
		[]any{[]any{big.NewInt(1), big.NewInt(2)}, []any{big.NewInt(3), big.NewInt(4)}},
	)
	want := "" +
		"0000000000000000000000000000000000000000000000000000000000000001" +
		"0000000000000000000000000000000000000000000000000000000000000002" +
		"0000000000000000000000000000000000000000000000000000000000000003" +
		"0000000000000000000000000000000000000000000000000000000000000004"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
