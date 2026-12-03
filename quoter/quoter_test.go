package quoter_test

import (
	"context"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
	"github.com/JackCC703/uniswap-v4-sdk-go/planner"
	"github.com/JackCC703/uniswap-v4-sdk-go/quoter"
)

const (
	selExactInSingle = "0xaa9d21cb" // quoteExactInputSingle(((address,address,uint24,int24,address),bool,uint128,bytes))
	selExactIn       = "0xca253dc9" // quoteExactInput((address,(address,uint24,int24,address,bytes)[],uint128))

	usdcAddr = "0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48"
	wethAddr = "0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2"
	daiAddr  = "0x6b175474e89094c44da98b954eedeac495271d0f"
	usdtAddr = "0xdac17f958d2ee523a2206206994597c13d831ec7"

	amountInUSDC = 100_000_000
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func wordHex(n uint64) string {
	return strings.Repeat("0", 64-len(big.NewInt(int64(n)).Text(16))) + big.NewInt(int64(n)).Text(16)
}

// fakeRPC answers eth_call by selector and records the calldata.
func fakeRPC(t *testing.T, replies map[string]string) (*quoter.Client, *[]string) {
	t.Helper()
	seen := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if req.Method != "eth_call" {
			t.Errorf("method %q, want eth_call", req.Method)
		}
		var call struct {
			To   string `json:"to"`
			Data string `json:"data"`
		}
		if err := json.Unmarshal(req.Params[0], &call); err != nil {
			t.Errorf("decode call: %v", err)
			return
		}
		if call.To != quoter.MainnetV4Quoter {
			t.Errorf("to %q, want V4Quoter", call.To)
		}
		seen = append(seen, call.Data)
		result, ok := replies[call.Data[:10]]
		if !ok {
			w.Write([]byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"execution reverted"}}`))
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": result})
	}))
	t.Cleanup(srv.Close)
	return quoter.NewClient(srv.URL), &seen
}

func pools(t *testing.T) (usdc, weth, dai, usdt entities.Currency) {
	t.Helper()
	return entities.MustToken(1, usdcAddr, "USDC", "USD Coin", 6),
		entities.MustToken(1, wethAddr, "WETH", "Wrapped Ether", 18),
		entities.MustToken(1, daiAddr, "DAI", "Dai Stablecoin", 18),
		entities.MustToken(1, usdtAddr, "USDT", "Tether USD", 6)
}

func singleKey(t *testing.T, usdc, weth entities.Currency) entities.PoolKey {
	t.Helper()
	k, err := entities.NewPoolKey(usdc, weth, 500, 10, entities.AddressZero)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func pathKeys() []planner.PathKey {
	return []planner.PathKey{
		{IntermediateCurrency: daiAddr, Fee: 100, TickSpacing: 1, Hooks: entities.AddressZero},
		{IntermediateCurrency: usdtAddr, Fee: 3000, TickSpacing: 60, Hooks: entities.AddressZero},
	}
}

// The fixtures are ethers-encoded calldata for the same V4Quoter calls, which
// were executed against mainnet to confirm the ABI; a mismatch means the Go
// encoder disagrees with ethers.
func TestQuoteExactInSingleMatchesCapturedCalldata(t *testing.T) {
	usdc, weth, _, _ := pools(t)
	amount := new(big.Int).SetUint64(amountInUSDC)
	want := fixture(t, "quote_single.hex")
	c, seen := fakeRPC(t, map[string]string{selExactInSingle: "0x" + wordHex(64082140500000015) + wordHex(42483)})

	q, err := c.QuoteExactInSingle(context.Background(), singleKey(t, usdc, weth), true, amount, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(*seen) != 1 {
		t.Fatalf("%d calls, want 1", len(*seen))
	}
	if (*seen)[0] != want {
		t.Errorf("calldata differs from captured fixture:\n got %s\nwant %s", (*seen)[0], want)
	}
	if q.AmountOut.String() != "64082140500000015" {
		t.Errorf("amount out %s", q.AmountOut)
	}
	if q.GasEstimate != 42483 {
		t.Errorf("gas %d", q.GasEstimate)
	}
}

func TestQuoteExactInMatchesCapturedCalldata(t *testing.T) {
	usdc, _, _, _ := pools(t)
	amount := new(big.Int).SetUint64(amountInUSDC)
	want := fixture(t, "quote_path.hex")
	c, seen := fakeRPC(t, map[string]string{selExactIn: "0x" + wordHex(31179) + wordHex(178493)})

	q, err := c.QuoteExactIn(context.Background(), usdc, pathKeys(), amount)
	if err != nil {
		t.Fatal(err)
	}
	if len(*seen) != 1 {
		t.Fatalf("%d calls, want 1", len(*seen))
	}
	if (*seen)[0] != want {
		t.Errorf("calldata differs from captured fixture:\n got %s\nwant %s", (*seen)[0], want)
	}
	if q.AmountOut.String() != "31179" {
		t.Errorf("amount out %s", q.AmountOut)
	}
	if q.GasEstimate != 178493 {
		t.Errorf("gas %d", q.GasEstimate)
	}
}

func TestRejectsBadInputs(t *testing.T) {
	usdc, weth, _, _ := pools(t)
	c, seen := fakeRPC(t, map[string]string{})
	key := singleKey(t, usdc, weth)

	cases := []struct {
		name string
		call func() error
	}{
		{"nil amount", func() error {
			_, err := c.QuoteExactInSingle(context.Background(), key, true, nil, nil)
			return err
		}},
		{"zero amount", func() error {
			_, err := c.QuoteExactInSingle(context.Background(), key, true, big.NewInt(0), nil)
			return err
		}},
		{"negative amount", func() error {
			_, err := c.QuoteExactInSingle(context.Background(), key, true, big.NewInt(-1), nil)
			return err
		}},
		{"nil currency", func() error {
			_, err := c.QuoteExactIn(context.Background(), nil, pathKeys(), big.NewInt(1))
			return err
		}},
		{"empty path", func() error {
			_, err := c.QuoteExactIn(context.Background(), usdc, nil, big.NewInt(1))
			return err
		}},
		{"bad path address", func() error {
			bad := []planner.PathKey{{IntermediateCurrency: "0x1234", Fee: 100, TickSpacing: 1, Hooks: entities.AddressZero}}
			_, err := c.QuoteExactIn(context.Background(), usdc, bad, big.NewInt(1))
			return err
		}},
	}
	for _, tc := range cases {
		if err := tc.call(); err == nil {
			t.Errorf("%s: expected an error", tc.name)
		}
	}
	if len(*seen) != 0 {
		t.Fatalf("%d RPC calls for rejected inputs, want 0", len(*seen))
	}
}

func TestRejectsShortAndEmptyResults(t *testing.T) {
	usdc, weth, _, _ := pools(t)
	amount := new(big.Int).SetUint64(amountInUSDC)
	key := singleKey(t, usdc, weth)

	for _, reply := range []string{"0x00", "0x"} {
		c, _ := fakeRPC(t, map[string]string{selExactInSingle: reply})
		if _, err := c.QuoteExactInSingle(context.Background(), key, true, amount, nil); err == nil {
			t.Errorf("reply %q: expected an error", reply)
		}
	}
}

func TestMainnetV4Quoter(t *testing.T) {
	rpcURL := os.Getenv("FORK_RPC_URL")
	if rpcURL == "" {
		t.Skip("set FORK_RPC_URL to a mainnet RPC to run the live quoter test")
	}
	// Force IPv4: some sandboxes advertise an IPv6 route that accepts the
	// connection and then refuses writes. Every mainnet RPC answers over IPv4.
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	hc := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp4", addr)
		},
	}}
	c := quoter.NewClientWithHTTP(rpcURL, quoter.MainnetV4Quoter, hc)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	usdc, weth, _, _ := pools(t)
	amount := new(big.Int).SetUint64(amountInUSDC)
	q, err := c.QuoteExactInSingle(ctx, singleKey(t, usdc, weth), true, amount, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("100 USDC -> %s WETH, gas %d", q.AmountOut, q.GasEstimate)
	if q.AmountOut.Sign() <= 0 {
		t.Fatal("a positive input must quote a positive output")
	}
	// 100 USDC cannot buy a whole ether at any plausible price.
	if q.AmountOut.Cmp(big.NewInt(1e18)) >= 0 {
		t.Fatalf("implausible output %s", q.AmountOut)
	}

	p, err := c.QuoteExactIn(ctx, usdc, pathKeys(), amount)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("100 USDC -> %s USDT via DAI, gas %d", p.AmountOut, p.GasEstimate)
	if p.AmountOut.Sign() <= 0 {
		t.Fatal("a positive input must quote a positive output")
	}
}
