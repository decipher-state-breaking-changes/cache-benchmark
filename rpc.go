package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// RPCClient is a tiny JSON-RPC 2.0 client over HTTP (standard library only).
type RPCClient struct {
	URL  string
	HTTP *http.Client
}

func NewRPCClient(url string, timeout time.Duration) *RPCClient {
	return &RPCClient{URL: url, HTTP: &http.Client{Timeout: timeout}}
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (c *RPCClient) call(method string, params []any, out any) error {
	body, _ := json.Marshal(rpcRequest{JSONRPC: "2.0", ID: 1, Method: method, Params: params})
	resp, err := c.HTTP.Post(c.URL, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("http %d: %s", resp.StatusCode, truncate(data, 200))
	}
	var r rpcResponse
	if err := json.Unmarshal(data, &r); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	if r.Error != nil {
		return fmt.Errorf("rpc error %d: %s", r.Error.Code, r.Error.Message)
	}
	return json.Unmarshal(r.Result, out)
}

// ExecutionWitness is the result of debug_executionWitness (canonical mode).
// `State` holds the RLP trie nodes touched by the block — the cache workload.
type ExecutionWitness struct {
	State   []string `json:"state"`
	Codes   []string `json:"codes"`
	Keys    []string `json:"keys"`
	Headers []string `json:"headers"`
}

// ExecutionWitness calls debug_executionWitness(blockNumber, mode).
func (c *RPCClient) ExecutionWitness(block uint64, mode string) (*ExecutionWitness, error) {
	var w ExecutionWitness
	err := c.call("debug_executionWitness", []any{fmt.Sprintf("0x%x", block), mode}, &w)
	return &w, err
}

// BlockNumber calls eth_blockNumber.
func (c *RPCClient) BlockNumber() (uint64, error) {
	var hexs string
	if err := c.call("eth_blockNumber", []any{}, &hexs); err != nil {
		return 0, err
	}
	return parseHexUint(hexs)
}

func parseHexUint(s string) (uint64, error) {
	return strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 64)
}

func truncate(b []byte, n int) string {
	if len(b) > n {
		return string(b[:n])
	}
	return string(b)
}
