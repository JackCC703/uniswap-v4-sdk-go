package positions_test

import (
	"encoding/hex"
	"encoding/json"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
	"github.com/JackCC703/uniswap-v4-sdk-go/positions"
)

type fixture struct {
	Pool struct {
		Currency0    string `json:"currency0"`
		Currency1    string `json:"currency1"`
		Fee          uint32 `json:"fee"`
		TickSpacing  int32  `json:"tickSpacing"`
		Hooks        string `json:"hooks"`
		SqrtRatioX96 string `json:"sqrtRatioX96"`
		Liquidity    string `json:"liquidity"`
		TickCurrent  int    `json:"tickCurrent"`
	} `json:"pool"`
	Position struct {
		Liquidity string `json:"liquidity"`
		TickLower int32  `json:"tickLower"`
		TickUpper int32  `json:"tickUpper"`
	} `json:"position"`
	Recipient string `json:"recipient"`
	TokenID   string `json:"tokenId"`
	Deadline  string `json:"deadline"`
	Slippage  string `json:"slippage"`
	Amounts   struct {
		Mint0     string `json:"mint0"`
		Mint1     string `json:"mint1"`
		Burn0     string `json:"burn0"`
		Burn1     string `json:"burn1"`
		Decrease0 string `json:"decrease0"`
		Decrease1 string `json:"decrease1"`
	} `json:"amounts"`
	PermitBatch struct {
		Details []struct {
			Token      string `json:"token"`
			Amount     string `json:"amount"`
			Expiration string `json:"expiration"`
			Nonce      string `json:"nonce"`
		} `json:"details"`
		Spender     string `json:"spender"`
		SigDeadline string `json:"sigDeadline"`
	} `json:"permitBatch"`
	Cases map[string]struct {
		Calldata string `json:"calldata"`
		Value    string `json:"value"`
	} `json:"cases"`
}

func load(t *testing.T) (*fixture, *entities.Pool, *entities.Position) {
	t.Helper()
	b, err := os.ReadFile("../testdata/position_calldata.json")
	if err != nil {
		t.Fatal(err)
	}
	var f fixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}

	usdc := entities.MustToken(1, f.Pool.Currency0, "USDC", "USD Coin", 6)
	weth := entities.MustToken(1, f.Pool.Currency1, "WETH", "Wrapped Ether", 18)
	pool, err := entities.NewPool(usdc, weth, f.Pool.Fee, f.Pool.TickSpacing, f.Pool.Hooks,
		mustBig(t, f.Pool.SqrtRatioX96), mustBig(t, f.Pool.Liquidity), f.Pool.TickCurrent)
	if err != nil {
		t.Fatal(err)
	}
	pos, err := entities.NewPosition(pool, f.Position.TickLower, f.Position.TickUpper, mustBig(t, f.Position.Liquidity))
	if err != nil {
		t.Fatal(err)
	}
	return &f, pool, pos
}

func mustBig(t *testing.T, s string) *big.Int {
	t.Helper()
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		t.Fatalf("bad integer %q", s)
	}
	return n
}

func rat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("bad fraction %q", s)
	}
	return r
}

func compare(t *testing.T, name string, got positions.CallParameters, want struct {
	Calldata string `json:"calldata"`
	Value    string `json:"value"`
}) {
	t.Helper()
	if got.Calldata != want.Calldata {
		t.Errorf("%s: calldata differs\n got %s\nwant %s", name, got.Calldata, want.Calldata)
	}
	gv, ok := new(big.Int).SetString(strings.TrimPrefix(got.Value, "0x"), 16)
	if !ok {
		t.Fatalf("%s: bad value %q", name, got.Value)
	}
	wv, ok := new(big.Int).SetString(strings.TrimPrefix(want.Value, "0x"), 16)
	if !ok {
		t.Fatalf("%s: bad fixture value %q", name, want.Value)
	}
	if gv.Cmp(wv) != 0 {
		t.Errorf("%s: value %s, want %s", name, got.Value, want.Value)
	}
}

func TestAmountsMatchReference(t *testing.T) {
	f, _, pos := load(t)
	wants := map[string][2]string{
		"mint":     {f.Amounts.Mint0, f.Amounts.Mint1},
		"burn":     {f.Amounts.Burn0, f.Amounts.Burn1},
		"decrease": {f.Amounts.Decrease0, f.Amounts.Decrease1},
	}
	gotMint0, gotMint1 := pos.MintAmountsWithSlippage(rat(t, f.Slippage))
	gotBurn0, gotBurn1 := pos.BurnAmountsWithSlippage(rat(t, f.Slippage))
	half, err := entities.NewPosition(pos.Pool, pos.TickLower, pos.TickUpper, new(big.Int).Div(pos.Liquidity, big.NewInt(2)))
	if err != nil {
		t.Fatal(err)
	}
	gotDec0, gotDec1 := half.BurnAmountsWithSlippage(rat(t, f.Slippage))

	got := map[string][2]string{
		"mint":     {gotMint0.String(), gotMint1.String()},
		"burn":     {gotBurn0.String(), gotBurn1.String()},
		"decrease": {gotDec0.String(), gotDec1.String()},
	}
	for name, want := range wants {
		if got[name] != want {
			t.Errorf("%s amounts %v, want %v", name, got[name], want)
		}
	}
}

func TestBuildMintMatchesReference(t *testing.T) {
	f, _, pos := load(t)
	got, err := positions.BuildMint(positions.MintParams{
		Position:  pos,
		Recipient: f.Recipient,
		Slippage:  rat(t, f.Slippage),
		Deadline:  mustBig(t, f.Deadline),
	})
	if err != nil {
		t.Fatal(err)
	}
	compare(t, "mint", got, f.Cases["mint"])
}

func TestBuildMintWithPermitMatchesReference(t *testing.T) {
	f, _, pos := load(t)
	sig, err := hex.DecodeString(strings.TrimPrefix("0x1234", "0x"))
	if err != nil {
		t.Fatal(err)
	}
	batch := positions.PermitBatch{Spender: f.PermitBatch.Spender, SigDeadline: mustBig(t, f.PermitBatch.SigDeadline)}
	for _, d := range f.PermitBatch.Details {
		batch.Details = append(batch.Details, positions.PermitDetails{
			Token:      d.Token,
			Amount:     mustBig(t, d.Amount),
			Expiration: mustBig(t, d.Expiration),
			Nonce:      mustBig(t, d.Nonce),
		})
	}
	got, err := positions.BuildMint(positions.MintParams{
		Position:  pos,
		Recipient: f.Recipient,
		Slippage:  rat(t, f.Slippage),
		Deadline:  mustBig(t, f.Deadline),
		Permit:    &positions.BatchPermit{Owner: f.Recipient, Batch: batch, Signature: sig},
	})
	if err != nil {
		t.Fatal(err)
	}
	compare(t, "mintWithPermit", got, f.Cases["mintWithPermit"])
}

func TestBuildMintWithPoolMatchesReference(t *testing.T) {
	f, _, pos := load(t)
	got, err := positions.BuildMint(positions.MintParams{
		Position:               pos,
		Recipient:              f.Recipient,
		Slippage:               rat(t, f.Slippage),
		Deadline:               mustBig(t, f.Deadline),
		CreatePoolSqrtPriceX96: mustBig(t, f.Pool.SqrtRatioX96),
	})
	if err != nil {
		t.Fatal(err)
	}
	compare(t, "mintWithPool", got, f.Cases["mintWithPool"])
}

func TestBuildIncreaseMatchesReference(t *testing.T) {
	f, _, pos := load(t)
	got, err := positions.BuildIncrease(positions.IncreaseParams{
		Position: pos,
		TokenID:  mustBig(t, f.TokenID),
		Slippage: rat(t, f.Slippage),
		Deadline: mustBig(t, f.Deadline),
	})
	if err != nil {
		t.Fatal(err)
	}
	compare(t, "increase", got, f.Cases["increase"])
}

func TestBuildDecreaseMatchesReference(t *testing.T) {
	f, _, pos := load(t)
	got, err := positions.BuildDecrease(positions.DecreaseParams{
		Position:  pos,
		TokenID:   mustBig(t, f.TokenID),
		Liquidity: new(big.Int).Div(pos.Liquidity, big.NewInt(2)),
		Slippage:  rat(t, f.Slippage),
		Deadline:  mustBig(t, f.Deadline),
	})
	if err != nil {
		t.Fatal(err)
	}
	compare(t, "decrease", got, f.Cases["decrease"])
}

func TestBuildBurnMatchesReference(t *testing.T) {
	f, _, pos := load(t)
	got, err := positions.BuildBurn(positions.BurnParams{
		Position: pos,
		TokenID:  mustBig(t, f.TokenID),
		Slippage: rat(t, f.Slippage),
		Deadline: mustBig(t, f.Deadline),
	})
	if err != nil {
		t.Fatal(err)
	}
	compare(t, "burn", got, f.Cases["burn"])
}

func TestBuildCollectMatchesReference(t *testing.T) {
	f, _, pos := load(t)
	got, err := positions.BuildCollect(positions.CollectParams{
		Position:  pos,
		TokenID:   mustBig(t, f.TokenID),
		Recipient: f.Recipient,
		Deadline:  mustBig(t, f.Deadline),
	})
	if err != nil {
		t.Fatal(err)
	}
	compare(t, "collect", got, f.Cases["collect"])
}

func TestPositionValidation(t *testing.T) {
	f, pool, _ := load(t)
	cases := []struct {
		name string
		run  func() error
	}{
		{"inverted range", func() error {
			_, err := entities.NewPosition(pool, 203000, 202000, mustBig(t, f.Position.Liquidity))
			return err
		}},
		{"tick spacing", func() error {
			_, err := entities.NewPosition(pool, 202005, 203000, mustBig(t, f.Position.Liquidity))
			return err
		}},
		{"outside bounds", func() error {
			_, err := entities.NewPosition(pool, -887280, 0, mustBig(t, f.Position.Liquidity))
			return err
		}},
		{"zero liquidity", func() error {
			_, err := entities.NewPosition(pool, 202000, 203000, big.NewInt(0))
			return err
		}},
	}
	for _, tc := range cases {
		if err := tc.run(); err == nil {
			t.Errorf("%s: expected an error", tc.name)
		}
	}
}

func TestRejectsBadParameters(t *testing.T) {
	f, _, pos := load(t)
	slippage := rat(t, f.Slippage)
	deadline := mustBig(t, f.Deadline)
	tokenID := mustBig(t, f.TokenID)

	cases := []struct {
		name string
		run  func() error
	}{
		{"missing deadline", func() error {
			_, err := positions.BuildMint(positions.MintParams{Position: pos, Recipient: f.Recipient, Slippage: slippage})
			return err
		}},
		{"bad recipient", func() error {
			_, err := positions.BuildMint(positions.MintParams{Position: pos, Recipient: "0x1234", Slippage: slippage, Deadline: deadline})
			return err
		}},
		{"native on token pool", func() error {
			_, err := positions.BuildMint(positions.MintParams{Position: pos, Recipient: f.Recipient, Slippage: slippage, Deadline: deadline, UseNative: true})
			return err
		}},
		{"missing token id", func() error {
			_, err := positions.BuildIncrease(positions.IncreaseParams{Position: pos, Slippage: slippage, Deadline: deadline})
			return err
		}},
		{"decrease over position", func() error {
			over := new(big.Int).Add(pos.Liquidity, big.NewInt(1))
			_, err := positions.BuildDecrease(positions.DecreaseParams{Position: pos, TokenID: tokenID, Liquidity: over, Slippage: slippage, Deadline: deadline})
			return err
		}},
		{"zero decrease", func() error {
			_, err := positions.BuildDecrease(positions.DecreaseParams{Position: pos, TokenID: tokenID, Liquidity: big.NewInt(0), Slippage: slippage, Deadline: deadline})
			return err
		}},
	}
	for _, tc := range cases {
		if err := tc.run(); err == nil {
			t.Errorf("%s: expected an error", tc.name)
		}
	}
}

// A native mint must send ETH as value and sweep the unspent part back.
func TestBuildMintNativeShape(t *testing.T) {
	native := entities.NewNative(1, "ETH", "Ether", 18)
	usdc := entities.MustToken(1, "0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48", "USDC", "USD Coin", 6)
	pool, err := entities.NewPool(native, usdc, 500, 10, entities.AddressZero,
		mustBig(t, "79228162514264337593543950336"), big.NewInt(1_000_000), 0)
	if err != nil {
		t.Fatal(err)
	}
	pos, err := entities.NewPosition(pool, -60, 60, big.NewInt(1_000_000))
	if err != nil {
		t.Fatal(err)
	}
	got, err := positions.BuildMint(positions.MintParams{
		Position:  pos,
		Recipient: "0x1111111111111111111111111111111111111111",
		Slippage:  big.NewRat(1, 100),
		Deadline:  big.NewInt(1893456000),
		UseNative: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	amount0Max, _ := pos.MintAmountsWithSlippage(big.NewRat(1, 100))
	if got.Value != "0x"+amount0Max.Text(16) {
		t.Errorf("value %s, want amount0Max %s", got.Value, amount0Max)
	}
	if !strings.HasPrefix(got.Calldata, "0xdd46508f") {
		t.Errorf("calldata does not start with modifyLiquidities: %s", got.Calldata[:10])
	}
	// The plan holds MINT_POSITION, SETTLE_PAIR and SWEEP: 3 actions.
	plain, err := positions.BuildMint(positions.MintParams{
		Position:  pos,
		Recipient: "0x1111111111111111111111111111111111111111",
		Slippage:  big.NewRat(1, 100),
		Deadline:  big.NewInt(1893456000),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Calldata == plain.Calldata {
		t.Error("native mint should add a SWEEP action")
	}
}
