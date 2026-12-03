// Package ethrpc is the minimal JSON-RPC client the lens packages share: one
// eth_call against a single contract, with the node's error surfaced.
package ethrpc

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client sends eth_call requests to one JSON-RPC endpoint.
type Client struct {
	url  string
	http *http.Client
}

// New returns a client for url. A nil http client means one with a 30s
// timeout.
func New(url string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{url: url, http: hc}
}

// Call executes data against to at the node's latest block and returns the
// raw result bytes.
func (c *Client) Call(ctx context.Context, to string, data []byte) ([]byte, error) {
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "eth_call",
		"params": []any{
			map[string]string{"to": to, "data": "0x" + hex.EncodeToString(data)},
			"latest",
		},
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("content-type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("eth_call: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("eth_call: read response: %w", err)
	}

	var out struct {
		Result string `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Data    string `json:"data"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("eth_call: decode response: %w", err)
	}
	if out.Error != nil {
		return nil, fmt.Errorf("eth_call: %s %s", out.Error.Message, out.Error.Data)
	}
	if out.Result == "" {
		return nil, fmt.Errorf("eth_call: empty result")
	}
	return hex.DecodeString(strings.TrimPrefix(out.Result, "0x"))
}
