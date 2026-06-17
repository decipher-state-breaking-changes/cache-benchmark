package main

import "fmt"

// Trace is the workload: one entry per block, each the set of node IDs that block
// accessed (in the order returned by the source). Replayed in block order.
type Trace [][]NodeID

func (t Trace) Accesses() int64 {
	var n int64
	for _, b := range t {
		n += int64(len(b))
	}
	return n
}

// Distinct returns the number of unique node IDs across the whole trace. This is the
// COMPULSORY-MISS FLOOR: even an unbounded cache misses each node once (first sight),
// so the best achievable hit rate is (accesses - distinct) / accesses.
func (t Trace) Distinct() int {
	seen := make(map[NodeID]struct{})
	for _, b := range t {
		for _, id := range b {
			seen[id] = struct{}{}
		}
	}
	return len(seen)
}

// LoadTrace pulls blocks [start, end] from the source into memory once, so a capacity
// sweep can replay them many times without re-fetching.
func LoadTrace(src BlockSource, start, end uint64, progress func(done, total uint64)) (Trace, error) {
	total := end - start + 1
	t := make(Trace, 0, total)
	for n := start; n <= end; n++ {
		ids, err := src.Nodes(n)
		if err != nil {
			return nil, fmt.Errorf("load block %d: %w", n, err)
		}
		t = append(t, ids)
		if progress != nil {
			progress(n-start+1, total)
		}
	}
	return t, nil
}

// Metrics is the outcome of replaying a trace through one cache at one capacity.
type Metrics struct {
	Cache    string
	Capacity int
	Accesses int64
	Hits     int64
	Misses   int64
}

func (m Metrics) HitRate() float64 {
	if m.Accesses == 0 {
		return 0
	}
	return float64(m.Hits) / float64(m.Accesses)
}

func (m Metrics) MissRate() float64 { return 1 - m.HitRate() }

// Replay drives the cache through the trace block by block, counting hits and misses.
// This is the whole benchmark: fewer misses at equal capacity == a better policy
// (fewer cold trie nodes the builder must ship in a witness).
func Replay(c Cache, t Trace) Metrics {
	m := Metrics{Cache: c.Name()}
	for _, block := range t {
		for _, id := range block {
			m.Accesses++
			if c.Access(id) {
				m.Hits++
			} else {
				m.Misses++
			}
		}
	}
	return m
}
