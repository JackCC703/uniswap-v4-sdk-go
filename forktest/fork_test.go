// Package forktest executes swaps built by this SDK against a fork of mainnet,
// so the encoding is checked by the PoolManager itself and not only by
// comparison with the TypeScript reference.
//
// The test skips unless FORK_RPC_URL points at an Ethereum mainnet RPC:
//
//	FORK_RPC_URL=https://ethereum-rpc.publicnode.com go test ./forktest -v
//
// It needs anvil on PATH (or under ~/.foundry/bin) and forks at the RPC's
// latest block. The fork is local and throwaway: an existing USDC holder is
// impersonated, so no key or funds are involved.
package forktest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/JackCC703/uniswap-v4-sdk-go"
	"github.com/JackCC703/uniswap-v4-sdk-go/abi"
	"github.com/JackCC703/uniswap-v4-sdk-go/entities"
	"github.com/JackCC703/uniswap-v4-sdk-go/positions"
	"github.com/JackCC703/uniswap-v4-sdk-go/router"
)

// Mainnet addresses, taken from @uniswap/sdk-core's CHAIN_TO_ADDRESSES_MAP and
// @uniswap/universal-router-sdk, not from memory.
const (
	usdcAddr    = "0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48"
	wethAddr    = "0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2"
	routerAddr  = "0x66a9893cc07d91d95644aedd05d03f95e1dba8af" // Universal Router 2.0
	permit2Addr = "0x000000000022d473030f116ddee9f6b43ac78ba3"
	poolMgrAddr = "0x000000000004444c5dc75cb358380d2e3de08a90"

	// The Uniswap v3 USDC/WETH 0.05% pool, which holds far more USDC than the
	// test swap needs. Binance hot wallets are a tempting choice here and are
	// not usable: Circle has blacklisted several, and the transfer fails with
	// "Blacklistable: account is blacklisted" long before the swap runs.
	whale = "0x88e6a0c2ddd26feeb64f039a2c41296fcb3f5640"

	// The mainnet WETH/USDC 0.05% pool, read from StateView at the fork block:
	// slot0 = (1989152484005535484520869265370716, 202627), liquidity below.
	poolFee     = 500
	poolSpacing = 10
	poolSqrt    = "1989152484005535484520869265370716"
	poolLiq     = "725290104243800"
	poolTick    = 202627
)

func TestForkSwap(t *testing.T) {
	c, pool := setupFork(t)

	const amountIn = 100_000_000 // 100 USDC
	mp, plan, err := sdk.BuildSwap(sdk.Swap{
		Pool:         pool,
		ZeroForOne:   true, // USDC in, WETH out
		AmountIn:     big.NewInt(amountIn),
		AmountOutMin: big.NewInt(0),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("plan: %s", plan.ActionsHex())
	t.Logf("router calldata: %s", mp.Calldata)

	usdcBefore := c.erc20Balance(t, usdcAddr, whale)
	wethBefore := c.erc20Balance(t, wethAddr, whale)

	hash, err := c.send(whale, routerAddr, mustHex(mp.Calldata), nil)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if err := c.waitReceipt(hash); err != nil {
		t.Fatalf("execute reverted: %v", err)
	}

	usdcAfter := c.erc20Balance(t, usdcAddr, whale)
	wethAfter := c.erc20Balance(t, wethAddr, whale)

	spent := new(big.Int).Sub(usdcBefore, usdcAfter)
	got := new(big.Int).Sub(wethAfter, wethBefore)

	if spent.Cmp(big.NewInt(amountIn)) != 0 {
		t.Fatalf("USDC spent = %s, want %d", spent, amountIn)
	}
	if got.Sign() <= 0 {
		t.Fatalf("WETH received = %s, want > 0", got)
	}
	t.Logf("tx %s: spent %s USDC, received %s WETH", hash, spent, got)
}

// TestForkSwapExactOut asks for an exact amount of WETH and lets the router
// work out the USDC cost. SETTLE_ALL is bounded by amountInMaximum, so the
// assertion is a range: the exact output, paid within the cap.
func TestForkSwapExactOut(t *testing.T) {
	c, pool := setupFork(t)

	const (
		amountOut       = 63_100_000_000_000_000 // 0.0631 WETH
		amountInMaximum = 110_000_000            // 110 USDC
	)
	mp, plan, err := sdk.BuildSwapExactOut(sdk.SwapExactOut{
		Pool:            pool,
		ZeroForOne:      true, // USDC in, WETH out
		AmountOut:       big.NewInt(amountOut),
		AmountInMaximum: big.NewInt(amountInMaximum),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("plan: %s", plan.ActionsHex())

	usdcBefore := c.erc20Balance(t, usdcAddr, whale)
	wethBefore := c.erc20Balance(t, wethAddr, whale)

	hash, err := c.send(whale, routerAddr, mustHex(mp.Calldata), nil)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if err := c.waitReceipt(hash); err != nil {
		t.Fatalf("execute reverted: %v", err)
	}

	usdcAfter := c.erc20Balance(t, usdcAddr, whale)
	wethAfter := c.erc20Balance(t, wethAddr, whale)

	spent := new(big.Int).Sub(usdcBefore, usdcAfter)
	got := new(big.Int).Sub(wethAfter, wethBefore)

	if got.Cmp(big.NewInt(amountOut)) != 0 {
		t.Fatalf("WETH received = %s, want exactly %d", got, amountOut)
	}
	if spent.Sign() <= 0 || spent.Cmp(big.NewInt(amountInMaximum)) > 0 {
		t.Fatalf("USDC spent = %s, want 0 < spent <= %d", spent, amountInMaximum)
	}
	t.Logf("tx %s: spent %s USDC, received %s WETH", hash, spent, got)
}

// TestForkMintPosition mints a single-sided USDC position through the deployed
// PositionManager. The range sits above the current tick, so the mint spends
// only currency0 (USDC) and the assertion can be an exact bound on one token.
func TestForkMintPosition(t *testing.T) {
	c, pool := setupFork(t)

	const liquidity = "1000000000000" // 1e12: roughly 1.8 USDC across the range
	liq, ok := new(big.Int).SetString(liquidity, 10)
	if !ok {
		t.Fatal("bad liquidity")
	}
	pos, err := entities.NewPosition(pool, 204000, 205000, liq)
	if err != nil {
		t.Fatal(err)
	}
	maxUint := new(big.Int).Lsh(big.NewInt(1), 256)
	maxUint.Sub(maxUint, big.NewInt(1))
	max160 := new(big.Int).Lsh(big.NewInt(1), 160)
	max160.Sub(max160, big.NewInt(1))
	max48 := new(big.Int).Lsh(big.NewInt(1), 48)
	max48.Sub(max48, big.NewInt(1))

	// PositionManager pays through Permit2, so the holder needs both the ERC-20
	// allowance to Permit2 and the Permit2 allowance to the manager.
	pm := positions.MainnetPositionManager
	if err := c.transact(t, whale, usdcAddr,
		encodeCall("approve(address,uint256)", []string{"address", "uint256"},
			[]any{addr(permit2Addr), maxUint}...), nil, "usdc->permit2"); err != nil {
		t.Fatal(err)
	}
	if err := c.transact(t, whale, permit2Addr,
		encodeCall("approve(address,address,uint160,uint48)", []string{"address", "address", "uint160", "uint48"},
			[]any{addr(usdcAddr), addr(pm), max160, max48}...), nil, "permit2->positionmanager"); err != nil {
		t.Fatal(err)
	}

	slippage := big.NewRat(5, 1000)
	amount0Max, _ := pos.MintAmountsWithSlippage(slippage)
	call, err := positions.BuildMint(positions.MintParams{
		Position:  pos,
		Recipient: whale,
		Slippage:  slippage,
		Deadline:  big.NewInt(time.Now().Add(time.Hour).Unix()),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("mint calldata: %s", call.Calldata[:20])

	nftsBefore := c.erc721Balance(t, pm, whale)
	usdcBefore := c.erc20Balance(t, usdcAddr, whale)

	if _, err := c.rpc("eth_call", map[string]string{
		"from": whale, "to": pm, "data": mustHex(call.Calldata),
	}, "latest"); err != nil {
		t.Fatalf("mint simulation: %v", err)
	}
	hash, err := c.send(whale, pm, mustHex(call.Calldata), nil)
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	if err := c.waitReceipt(hash); err != nil {
		t.Fatalf("mint reverted: %v", err)
	}

	spent := new(big.Int).Sub(usdcBefore, c.erc20Balance(t, usdcAddr, whale))
	nftsAfter := c.erc721Balance(t, pm, whale)
	if nftsAfter.Cmp(new(big.Int).Add(nftsBefore, big.NewInt(1))) != 0 {
		t.Fatalf("position NFTs %s -> %s, want one new token", nftsBefore, nftsAfter)
	}
	if spent.Sign() <= 0 || spent.Cmp(amount0Max) > 0 {
		t.Fatalf("USDC spent = %s, want 0 < spent <= %s", spent, amount0Max)
	}
	t.Logf("tx %s: minted with %s USDC, cap %s", hash, spent, amount0Max)
}

// setupFork starts an anvil fork, builds the WETH/USDC pool from mainnet state,
// and prepares the impersonated holder with gas and approvals for both swap
// shapes.
func setupFork(t *testing.T) (*client, *entities.Pool) {
	t.Helper()
	forkURL := os.Getenv("FORK_RPC_URL")
	if forkURL == "" {
		t.Skip("set FORK_RPC_URL to a mainnet RPC to run the fork test")
	}

	c := startAnvil(t, forkURL)

	usdc, err := entities.NewToken(1, usdcAddr, "USDC", "USD Coin", 6)
	if err != nil {
		t.Fatal(err)
	}
	weth, err := entities.NewToken(1, wethAddr, "WETH", "Wrapped Ether", 18)
	if err != nil {
		t.Fatal(err)
	}
	sqrt, ok := new(big.Int).SetString(poolSqrt, 10)
	if !ok {
		t.Fatal("bad sqrt price")
	}
	liq, ok := new(big.Int).SetString(poolLiq, 10)
	if !ok {
		t.Fatal("bad liquidity")
	}
	pool, err := entities.NewPool(usdc, weth, poolFee, poolSpacing, entities.AddressZero, sqrt, liq, poolTick)
	if err != nil {
		t.Fatal(err)
	}
	if pool.Key().Currency0 != usdcAddr || pool.Key().Currency1 != wethAddr {
		t.Fatalf("pool sorted unexpectedly: %s / %s", pool.Key().Currency0, pool.Key().Currency1)
	}

	// Fund gas and let the test act as the holder.
	if err := c.impersonate(whale); err != nil {
		t.Fatal(err)
	}
	if err := c.setBalance(whale, new(big.Int).Lsh(big.NewInt(1), 80)); err != nil {
		t.Fatal(err)
	}

	maxUint := new(big.Int).Lsh(big.NewInt(1), 256)
	maxUint.Sub(maxUint, big.NewInt(1))
	max160 := new(big.Int).Lsh(big.NewInt(1), 160)
	max160.Sub(max160, big.NewInt(1))
	max48 := new(big.Int).Lsh(big.NewInt(1), 48)
	max48.Sub(max48, big.NewInt(1))

	// The transfer path inside the router is not ours to choose: approve every
	// spender that could pull, so the test measures the encoding rather than an
	// allowance guess.
	approvals := []struct {
		name string
		to   string
		sig  string
		typ  []string
		vals []any
	}{
		{"usdc->permit2", usdcAddr, "approve(address,uint256)", []string{"address", "uint256"},
			[]any{addr(permit2Addr), maxUint}},
		{"permit2->router", permit2Addr, "approve(address,address,uint160,uint48)",
			[]string{"address", "address", "uint160", "uint48"},
			[]any{addr(usdcAddr), addr(routerAddr), max160, max48}},
		{"usdc->router", usdcAddr, "approve(address,uint256)", []string{"address", "uint256"},
			[]any{addr(routerAddr), maxUint}},
		{"usdc->poolmanager", usdcAddr, "approve(address,uint256)", []string{"address", "uint256"},
			[]any{addr(poolMgrAddr), maxUint}},
	}
	for _, a := range approvals {
		if err := c.transact(t, whale, a.to, encodeCall(a.sig, a.typ, a.vals...), nil, a.name); err != nil {
			t.Fatalf("%s: %v", a.name, err)
		}
	}

	return c, pool
}

// startAnvil forks forkURL on a free local port and returns a client for it.
func startAnvil(t *testing.T, forkURL string) *client {
	t.Helper()
	bin, err := exec.LookPath("anvil")
	if err != nil {
		home, _ := os.UserHomeDir()
		candidate := filepath.Join(home, ".foundry", "bin", "anvil")
		if _, statErr := os.Stat(candidate); statErr != nil {
			t.Skip("anvil not found; install foundry to run the fork test")
		}
		bin = candidate
	}

	// Take a port the OS says is free: a fixed one silently connects the test to
	// whatever stale anvil is still holding it.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("pick port: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()

	cmd := exec.Command(bin, "--fork-url", forkURL, "--port", fmt.Sprint(port), "--silent")
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start anvil: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	c := &client{url: fmt.Sprintf("http://127.0.0.1:%d", port)}
	deadline := time.Now().Add(3 * time.Minute)
	for {
		if _, err := c.blockNumber(); err == nil {
			return c
		}
		if time.Now().After(deadline) {
			t.Fatal("anvil did not become ready")
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// client is a minimal JSON-RPC client: anvil impersonates accounts, so the test
// never signs anything and needs no key material.
type client struct {
	url string
	id  atomic.Int64
}

func (c *client) rpc(method string, params ...any) (json.RawMessage, error) {
	if params == nil {
		params = []any{}
	}
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      c.id.Add(1),
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	resp, err := http.Post(c.url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Data    string `json:"data"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Error != nil {
		return nil, fmt.Errorf("%s: %s %s", method, out.Error.Message, out.Error.Data)
	}
	return out.Result, nil
}

func (c *client) blockNumber() (uint64, error) {
	raw, err := c.rpc("eth_blockNumber")
	if err != nil {
		return 0, err
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return 0, err
	}
	return parseHexUint(s)
}

func (c *client) impersonate(a string) error {
	_, err := c.rpc("anvil_impersonateAccount", a)
	return err
}

func (c *client) setBalance(a string, wei *big.Int) error {
	_, err := c.rpc("anvil_setBalance", a, hexBig(wei))
	return err
}

// send submits a transaction from an impersonated account.
func (c *client) send(from, to, data string, value *big.Int) (string, error) {
	if value == nil {
		value = big.NewInt(0)
	}
	tx := map[string]string{"from": from, "to": to, "data": data, "value": hexBig(value)}
	raw, err := c.rpc("eth_sendTransaction", tx)
	if err != nil {
		return "", err
	}
	var hash string
	return hash, json.Unmarshal(raw, &hash)
}

// transact sends a call and waits for it to succeed.
func (c *client) transact(t *testing.T, from, to string, data []byte, value *big.Int, what string) error {
	t.Helper()
	hash, err := c.send(from, to, "0x"+hexString(data), value)
	if err != nil {
		return err
	}
	if err := c.waitReceipt(hash); err != nil {
		return fmt.Errorf("%s (%s): %w", what, hash, err)
	}
	return nil
}

func (c *client) waitReceipt(hash string) error {
	deadline := time.Now().Add(2 * time.Minute)
	for {
		raw, err := c.rpc("eth_getTransactionReceipt", hash)
		if err != nil {
			return err
		}
		var r *struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		if r != nil {
			status, err := parseHexUint(r.Status)
			if err != nil {
				return err
			}
			if status != 1 {
				return fmt.Errorf("status %d", status)
			}
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("receipt timeout")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (c *client) call(to string, data []byte) ([]byte, error) {
	raw, err := c.rpc("eth_call", map[string]string{"to": to, "data": "0x" + hexString(data)}, "latest")
	if err != nil {
		return nil, err
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return fromHex(s)
}

func mustCall(t *testing.T, c *client, to string, data []byte) []byte {
	t.Helper()
	out, err := c.call(to, data)
	if err != nil {
		t.Fatalf("call %s: %v", to, err)
	}
	return out
}

func (c *client) erc20Balance(t *testing.T, token, holder string) *big.Int {
	t.Helper()
	out, err := c.call(token, encodeCall("balanceOf(address)", []string{"address"}, addr(holder)))
	if err != nil {
		t.Fatalf("balanceOf %s: %v", token, err)
	}
	return new(big.Int).SetBytes(out)
}

// erc721Balance reads balanceOf on an NFT contract, which shares the selector
// with ERC-20.
func (c *client) erc721Balance(t *testing.T, token, holder string) *big.Int {
	t.Helper()
	out, err := c.call(token, encodeCall("balanceOf(address)", []string{"address"}, addr(holder)))
	if err != nil {
		t.Fatalf("balanceOf %s: %v", token, err)
	}
	return new(big.Int).SetBytes(out)
}

func addr(s string) *big.Int {
	n, err := entities.AddressToBig(s)
	if err != nil {
		panic(err)
	}
	return n
}

func encodeCall(sig string, types []string, vals ...any) []byte {
	args, err := abi.EncodeString(types, vals)
	if err != nil {
		panic(err)
	}
	return append(router.Selector(sig), args...)
}

func mustHex(s string) string {
	if !strings.HasPrefix(s, "0x") {
		panic("not hex: " + s)
	}
	return s
}

func hexBig(n *big.Int) string { return "0x" + n.Text(16) }

func hexString(b []byte) string {
	const digits = "0123456789abcdef"
	var sb strings.Builder
	sb.Grow(len(b) * 2)
	for _, x := range b {
		sb.WriteByte(digits[x>>4])
		sb.WriteByte(digits[x&0x0f])
	}
	return sb.String()
}

func fromHex(s string) ([]byte, error) {
	s = strings.TrimPrefix(s, "0x")
	if len(s)%2 == 1 {
		s = "0" + s
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		if _, err := fmt.Sscanf(s[i*2:i*2+2], "%02x", &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func parseHexUint(s string) (uint64, error) {
	var n uint64
	if _, err := fmt.Sscanf(strings.TrimPrefix(s, "0x"), "%x", &n); err != nil {
		return 0, err
	}
	return n, nil
}
