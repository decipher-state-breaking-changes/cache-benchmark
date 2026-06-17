# psl-cache-bench

A tiny, **zero-dependency** Go harness for comparing **trie-node cache policies** on real
Ethereum block workloads. You implement a one-method `Cache` interface; the harness replays
each block's accessed state-trie nodes through it and reports the **hit rate** (equivalently,
the **miss rate**).

Why miss rate matters: this benchmark supports a *partial-stateless validator* design where a
validator keeps only a bounded cache of trie nodes and the block builder ships a **witness** for
whatever isn't cached. **Every cache miss is a trie node the witness must carry** — so a policy
with a lower miss rate at a given memory budget means smaller witnesses and a more efficient
protocol. The goal is a deterministic policy that beats LRU.

- **No external dependencies** — Go standard library only (no DuckDB, no web3 libs). Safe to
  push to GitHub and `go install`.
- **Data from a configurable Reth endpoint** via `debug_executionWitness` (archive node
  recommended), with an optional local file cache so reruns don't re-fetch.
- **Runs out of the box** with a synthetic workload (`-demo`) — no node required to try it.

## Quickstart (no node needed)

```bash
go run . -demo 300 -caps 50000,200000,800000
```

```
# demo mode: 300 synthetic Zipfian blocks (~4000 accesses each)
# blocks=300 accesses=1200000 distinct_nodes=208304 (compulsory floor) max_hit_rate=0.8264
cache  capacity  hit_rate  miss_rate  hits    misses  %_of_max
fifo   50000     0.7568    0.2432     908131  291869  91.6%
lru    50000     0.7797    0.2203     935661  264339  94.3%
...
```

## Real benchmark (against a Reth node)

The benchmark pulls each block's witness over JSON-RPC. Use an **archive** node to benchmark
arbitrary historical ranges (a pruned node only serves blocks inside its retained window).

```bash
go run . \
  -rpc http://127.0.0.1:8545 \
  -start 21000000 -end 21001000 \
  -caps 100000,500000,1000000,5000000 \
  -caches all \
  -cache-dir ./witness-cache
```

- `-cache-dir` saves each fetched block's node-set to a small file, so the **next run is
  instant** (and offline). Plain files — no database.
- Build a static binary to run anywhere: `go build -o psl-cache-bench .`

### Flags

| flag | default | meaning |
|------|---------|---------|
| `-rpc` | (none) | Reth JSON-RPC endpoint; required unless `-demo`. |
| `-start` | `0` | First block (inclusive). `0` ⇒ same as `-end`. |
| `-end` | `0` | Last block (inclusive). `0` with `-rpc` ⇒ chain tip. |
| `-caps` | `100000,500000,1000000` | Comma-separated capacities (max **nodes**) to sweep. |
| `-caches` | `all` | Comma-separated policy names, or `all`. |
| `-cache-dir` | (none) | Persist fetched witnesses here to skip re-fetching. |
| `-mode` | `canonical` | `debug_executionWitness` mode (`canonical`\|`legacy`). |
| `-timeout` | `180s` | Per-RPC timeout. |
| `-demo` | `0` | Run N synthetic Zipfian blocks instead of using RPC. |

### Reading the output

- `distinct_nodes` / `compulsory floor` — unique nodes in the trace. *Any* cache misses each
  node at least once (first sight), so this is the unavoidable miss count.
- `max_hit_rate` — the ceiling an **unbounded** cache would reach `(accesses-distinct)/accesses`.
- `%_of_max` — how close a policy gets to that ceiling at the given capacity. **This is the
  number to optimize**: 100% means it only ever misses on compulsory (first-touch) accesses.

## Implement your own cache

A cache is one file. Copy `fifo.go`, rename, implement two methods, and register it:

```go
package main

func init() { Register("mycache", func(capacity int) Cache { return NewMyCache(capacity) }) }

type MyCache struct {
	capacity int
	// ... your state ...
}

func NewMyCache(capacity int) *MyCache { /* ... */ return &MyCache{capacity: capacity} }

func (c *MyCache) Name() string { return "mycache" }

// Access records one access to id and returns whether it was already cached (a hit).
// On a miss, admit id and evict as needed so you never exceed `capacity` nodes.
func (c *MyCache) Access(id NodeID) bool {
	// 1. if id is resident: update your bookkeeping (recency/frequency), return true
	// 2. else: admit id, evict the victim your policy chooses if over capacity, return false
}
```

That's the entire contract (`cache.go`):

```go
type Cache interface {
	Access(id NodeID) (hit bool)
	Name() string
}
```

Then it shows up automatically:

```bash
go run . -demo 300 -caches lru,mycache
```

`NodeID` is `sha256(rlp_node_bytes)` — a stable content id. Two identical trie nodes (same
across blocks) get the same id, which is what makes a repeat access a hit. Capacity is in
**number of nodes**.

## How it works (design)

```
BlockSource (RPC or synthetic)  ->  Trace [][]NodeID  ->  Replay(cache, trace)  ->  Metrics
```

1. **Source** (`source.go`, `rpc.go`): fetch `debug_executionWitness(block,"canonical")`; its
   `state` array is the RLP trie nodes the block touched. Each is hashed to a `NodeID`.
2. **Trace** (`replay.go`): blocks loaded once into memory, so a capacity sweep replays without
   re-fetching.
3. **Replay**: for each node, in block order, call `cache.Access(id)` and tally hit/miss.

### Deliberate simplifications

- **Per-block sets, no intra-block order.** A witness lists the nodes a block touched as a set,
  not an ordered access trace, so within a block order is arbitrary. Block-granular miss counting
  (a node is "cold" for block N if not cached from earlier blocks) doesn't need intra-block order.
- **State trie nodes only.** `codes` and `keys` from the witness are ignored; the cache target is
  trie nodes. Add them to `rpcSource.Nodes` if you want to model bytecode/account caching too.
- **Content identity, not keccak.** `sha256(rlp)` is used as the id; it need not equal the real
  keccak trie hash, only be consistent within a run. (Avoids any keccak dependency.)
- **Deterministic policies.** For the partial-stateless use case, a policy must be a pure function
  of the block history (so every validator holds the identical cache). LRU/FIFO here are
  reference baselines; the deterministic candidate (e.g. S3-FIFO over canonical access order) is
  what you add and compare.

## Notes

- Change the module path in `go.mod` to your repo before publishing.
- Witnesses are large (MBs/block) and an archive node can be slow per call — use `-cache-dir`
  and start with a few hundred blocks.
