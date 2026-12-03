package stateview_test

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
	"github.com/JackCC703/uniswap-v4-sdk-go/stateview"
)

// Selectors were computed from the signatures and checked against the deployed
// mainnet StateView: a wrong selector makes the fake server miss, and the call
// fail instead of passing on a canned answer.
const (
	selSlot0     = "0xc815641c" // getSlot0(bytes32)
	selLiquidity = "0xfa6793d5" // getLiquidity(bytes32)
	selProtocol  = "0x9f3a348e" // getProtocolFees(bytes32)
	selFeeGrowth = "0x9ec538c8" // getFeeGrowthGlobals(bytes32)

	// State from the mainnet USDC/WETH 0.05% pool, read at block 26542079
	// (2026-12-03): sqrtPriceX96, tick, protocolFee, lpFee.
	liveSqrt   = "622727f464fc770549820d5eaf48"
	liveTick   = "31794"
	liveProto  = "7d07d"
	liveLP     = "1f4"
	liveLiq    = "27899ab029f73"
	poolID     = "0x4f88f7c99022eace4740c6898f59ce6a2e798a1e64ce54589720b7153eb224a7"
	usdcAddr   = "0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48"
	wethAddr   = "0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2"
	protoValue = 512125
)

func wordHex(n *big.Int) string {
	hex := n.Text(16)
	if len(hex) > 64 {
		hex = hex[len(hex)-64:]
	}
	return strings.Repeat("0", 64-len(hex)) + hex
}

func hexBig(t *testing.T, s string) *big.Int {
	t.Helper()
	n, ok := new(big.Int).SetString(s, 16)
	if !ok {
		t.Fatalf("bad hex %q", s)
	}
	return n
}

// fakeRPC answers eth_call by function selector and records the calldata.
func fakeRPC(t *testing.T, replies map[string]string) (*stateview.Client, *[]string) {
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
		if call.To != stateview.MainnetStateView {
			t.Errorf("to %q, want StateView", call.To)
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
	return stateview.NewClient(srv.URL), &seen
}

func TestSlot0DecodesPriceTickAndFees(t *testing.T) {
	sqrt := hexBig(t, liveSqrt)
	tick := hexBig(t, liveTick)
	proto := hexBig(t, liveProto)
	lp := hexBig(t, liveLP)
	reply := "0x" + wordHex(sqrt) + wordHex(tick) + wordHex(proto) + wordHex(lp)

	c, seen := fakeRPC(t, map[string]string{selSlot0: reply})
	slot, err := c.Slot0(context.Background(), poolID)
	if err != nil {
		t.Fatal(err)
	}
	if slot.SqrtPriceX96.Cmp(sqrt) != 0 {
		t.Errorf("sqrt %s, want %s", slot.SqrtPriceX96, sqrt)
	}
	if slot.Tick != 202644 {
		t.Errorf("tick %d, want 202644", slot.Tick)
	}
	if slot.ProtocolFee != protoValue {
		t.Errorf("protocol fee %d, want %d", slot.ProtocolFee, protoValue)
	}
	if slot.LPFee != 500 {
		t.Errorf("lp fee %d, want 500", slot.LPFee)
	}
	if len(*seen) != 1 {
		t.Fatalf("%d calls, want 1", len(*seen))
	}
	if want := selSlot0 + strings.TrimPrefix(poolID, "0x"); (*seen)[0] != want {
		t.Errorf("calldata %s, want %s", (*seen)[0], want)
	}
}

func TestSlot0DecodesNegativeTick(t *testing.T) {
	tickWord := new(big.Int).Lsh(big.NewInt(1), 256)
	tickWord.Sub(tickWord, big.NewInt(276324))
	reply := "0x" + wordHex(big.NewInt(1)) + wordHex(tickWord) + wordHex(big.NewInt(0)) + wordHex(big.NewInt(100))

	c, _ := fakeRPC(t, map[string]string{selSlot0: reply})
	slot, err := c.Slot0(context.Background(), poolID)
	if err != nil {
		t.Fatal(err)
	}
	if slot.Tick != -276324 {
		t.Fatalf("tick %d, want -276324", slot.Tick)
	}
}

func TestLiquidityAndFeeReads(t *testing.T) {
	liquidity := hexBig(t, liveLiq)
	c, _ := fakeRPC(t, map[string]string{
		selLiquidity: "0x" + wordHex(liquidity),
		selProtocol:  "0x" + wordHex(big.NewInt(7)) + wordHex(big.NewInt(9)),
		selFeeGrowth: "0x" + wordHex(big.NewInt(11)) + wordHex(big.NewInt(12)),
	})

	liq, err := c.Liquidity(context.Background(), poolID)
	if err != nil {
		t.Fatal(err)
	}
	if liq.Cmp(liquidity) != 0 {
		t.Errorf("liquidity %s, want %s", liq, liquidity)
	}

	a0, a1, err := c.ProtocolFees(context.Background(), poolID)
	if err != nil {
		t.Fatal(err)
	}
	if a0.Int64() != 7 || a1.Int64() != 9 {
		t.Errorf("protocol fees %s/%s, want 7/9", a0, a1)
	}

	f0, f1, err := c.FeeGrowthGlobals(context.Background(), poolID)
	if err != nil {
		t.Fatal(err)
	}
	if f0.Int64() != 11 || f1.Int64() != 12 {
		t.Errorf("fee growth %s/%s, want 11/12", f0, f1)
	}
}

func TestLoadPoolOrdersCurrenciesAndBuildsKey(t *testing.T) {
	sqrt := hexBig(t, liveSqrt)
	liquidity := hexBig(t, liveLiq)
	slot := "0x" + wordHex(sqrt) + wordHex(hexBig(t, liveTick)) + wordHex(big.NewInt(0)) + wordHex(big.NewInt(500))
	c, _ := fakeRPC(t, map[string]string{
		selSlot0:     slot,
		selLiquidity: "0x" + wordHex(liquidity),
	})

	usdc := entities.MustToken(1, usdcAddr, "USDC", "USD Coin", 6)
	weth := entities.MustToken(1, wethAddr, "WETH", "Wrapped Ether", 18)
	// Passed out of order on purpose: the pool sorts them.
	pool, err := c.LoadPool(context.Background(), weth, usdc, 500, 10, entities.AddressZero)
	if err != nil {
		t.Fatal(err)
	}
	if pool.Currency0.Address() != usdcAddr || pool.Currency1.Address() != wethAddr {
		t.Errorf("pool ordered %s/%s", pool.Currency0.Address(), pool.Currency1.Address())
	}
	if pool.SqrtRatioX96.Cmp(sqrt) != 0 {
		t.Errorf("sqrt %s, want %s", pool.SqrtRatioX96, sqrt)
	}
	if pool.Liquidity.Cmp(liquidity) != 0 {
		t.Errorf("liquidity %s, want %s", pool.Liquidity, liquidity)
	}
	if pool.TickCurrent != 202644 {
		t.Errorf("tick %d, want 202644", pool.TickCurrent)
	}
	id, err := pool.Key().ID()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(id, poolID) {
		t.Errorf("pool id %s, want %s", id, poolID)
	}
}

func TestRejectsBadPoolIDAndShortData(t *testing.T) {
	c, seen := fakeRPC(t, map[string]string{})
	if _, err := c.Slot0(context.Background(), "0x1234"); err == nil {
		t.Fatal("expected an error for a short pool id")
	}
	if len(*seen) != 0 {
		t.Fatalf("%d calls for a bad pool id, want 0", len(*seen))
	}

	c, _ = fakeRPC(t, map[string]string{selSlot0: "0x00"})
	if _, err := c.Slot0(context.Background(), poolID); err == nil {
		t.Fatal("expected an error for short return data")
	}
}

func TestMainnetStateView(t *testing.T) {
	rpcURL := os.Getenv("FORK_RPC_URL")
	if rpcURL == "" {
		t.Skip("set FORK_RPC_URL to a mainnet RPC to run the live StateView test")
	}
	// Force IPv4: some sandboxes advertise an IPv6 route that accepts the
	// connection and then refuses writes. Every mainnet RPC answers over IPv4.
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	hc := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp4", addr)
		},
	}}
	c := stateview.NewClientWithHTTP(rpcURL, stateview.MainnetStateView, hc)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	usdc := entities.MustToken(1, usdcAddr, "USDC", "USD Coin", 6)
	weth := entities.MustToken(1, wethAddr, "WETH", "Wrapped Ether", 18)
	pool, err := c.LoadPool(ctx, usdc, weth, 500, 10, entities.AddressZero)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sqrtPriceX96 %s tick %d liquidity %s", pool.SqrtRatioX96, pool.TickCurrent, pool.Liquidity)
	if pool.SqrtRatioX96.Sign() <= 0 {
		t.Fatal("sqrt price must be positive")
	}
	if pool.Liquidity.Sign() <= 0 {
		t.Fatal("in-range liquidity must be positive")
	}
	if pool.TickCurrent < -887272 || pool.TickCurrent > 887272 {
		t.Fatalf("tick %d outside the allowable range", pool.TickCurrent)
	}

	// Free public endpoints rate-limit a burst of calls; the read itself is
	// what is under test, not the endpoint's capacity.
	var slot stateview.Slot0
	for attempt := 0; ; attempt++ {
		slot, err = c.Slot0(ctx, poolID)
		if err == nil || !strings.Contains(err.Error(), "rate limit") || attempt == 3 {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		t.Fatal(err)
	}
	if slot.LPFee != 500 {
		t.Fatalf("lp fee %d, want 500", slot.LPFee)
	}
}
