package main

import "math/rand"

// syntheticSource generates a reproducible Zipfian workload (no RPC needed), so the
// harness runs out of the box: a small "hot" set of nodes recurs often, with a long
// cold tail — a rough stand-in for real Ethereum state access skew.
type syntheticSource struct {
	zipf     *rand.Zipf
	perBlock int
}

func newSynthetic(seed int64, universe uint64, perBlock int) *syntheticSource {
	rng := rand.New(rand.NewSource(seed))
	// s>1, v>=1; larger s => more skew. imax is the largest value returned.
	z := rand.NewZipf(rng, 1.07, 1, universe-1)
	return &syntheticSource{zipf: z, perBlock: perBlock}
}

func (s *syntheticSource) Nodes(block uint64) ([]NodeID, error) {
	ids := make([]NodeID, s.perBlock)
	for i := range ids {
		k := s.zipf.Uint64()
		var id NodeID
		for b := 0; b < 8; b++ { // spread the integer so distinct k -> distinct ID
			id[b] = byte(k >> (8 * b))
		}
		ids[i] = id
	}
	return ids, nil
}
