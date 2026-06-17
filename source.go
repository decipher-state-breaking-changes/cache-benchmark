package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// BlockSource yields the distinct trie-node IDs accessed by a given block.
// Plug in any source: RPC, files, your own export — the benchmark only needs this.
type BlockSource interface {
	Nodes(block uint64) ([]NodeID, error)
}

// rpcSource pulls debug_executionWitness from a reth endpoint and hashes the
// witness `state` (RLP trie nodes) into NodeIDs.
type rpcSource struct {
	client *RPCClient
	mode   string
}

func (s *rpcSource) Nodes(block uint64) ([]NodeID, error) {
	w, err := s.client.ExecutionWitness(block, s.mode)
	if err != nil {
		return nil, err
	}
	ids := make([]NodeID, 0, len(w.State))
	for _, h := range w.State {
		raw, err := hex.DecodeString(strings.TrimPrefix(h, "0x"))
		if err != nil {
			return nil, fmt.Errorf("block %d: bad hex node: %w", block, err)
		}
		ids = append(ids, nodeID(raw))
	}
	return ids, nil
}

// fileCache wraps a BlockSource and persists each block's IDs under dir as raw
// 32-byte records (<block>.ids), so repeat runs never re-hit RPC. Plain files — no DB.
type fileCache struct {
	dir   string
	inner BlockSource
}

func (c *fileCache) Nodes(block uint64) ([]NodeID, error) {
	path := filepath.Join(c.dir, fmt.Sprintf("%d.ids", block))
	if data, err := os.ReadFile(path); err == nil {
		return decodeIDs(data), nil
	}
	ids, err := c.inner.Nodes(block)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(c.dir, 0o755); err == nil {
		_ = os.WriteFile(path, encodeIDs(ids), 0o644)
	}
	return ids, nil
}

func encodeIDs(ids []NodeID) []byte {
	out := make([]byte, 0, len(ids)*32)
	for _, id := range ids {
		out = append(out, id[:]...)
	}
	return out
}

func decodeIDs(data []byte) []NodeID {
	ids := make([]NodeID, 0, len(data)/32)
	for i := 0; i+32 <= len(data); i += 32 {
		var id NodeID
		copy(id[:], data[i:i+32])
		ids = append(ids, id)
	}
	return ids
}
