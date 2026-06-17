package main

import (
	"crypto/sha256"
	"sort"
)

// NodeID is a stable content identifier for a trie node: sha256 of its RLP bytes.
// Identical nodes share an ID, so a node re-touched in a later block is a cache hit.
// (sha256 is used purely as a collision-resistant content hash — it need not equal
// the node's real keccak trie hash; only consistency within a run matters for the
// hit-rate measurement.)
type NodeID [32]byte

func nodeID(rlp []byte) NodeID { return sha256.Sum256(rlp) }

// Cache is the ONE interface you implement to benchmark a cache policy.
//
// Access records a single access to id and reports whether id was already resident
// (a hit). On a miss the cache must admit id, evicting entries as needed so it never
// holds more than its capacity (fixed at construction). Everything else — recency,
// frequency, eviction order, internal structure — is up to your policy.
//
// The benchmark only ever calls Access (in block order) and counts the returned
// hits/misses, so this is all you need to implement.
type Cache interface {
	Access(id NodeID) (hit bool)
	Name() string
}

// Factory builds a Cache with a fixed capacity (maximum number of cached nodes).
// capacity <= 0 means unbounded.
type Factory func(capacity int) Cache

var registry = map[string]Factory{}

// Register exposes a cache to the benchmark under name. Call it from an init() in
// your cache's source file (see lru.go for the pattern).
func Register(name string, f Factory) { registry[name] = f }

func cacheNames() []string {
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
