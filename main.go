package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

func main() {
	var (
		rpcURL   = flag.String("rpc", "", "reth JSON-RPC endpoint (archive node recommended), e.g. http://127.0.0.1:8545")
		start    = flag.Uint64("start", 0, "first block, inclusive (0 with -rpc means: same as -end)")
		end      = flag.Uint64("end", 0, "last block, inclusive (0 with -rpc means: chain tip)")
		capsStr  = flag.String("caps", "100000,500000,1000000", "comma-separated cache capacities (max nodes) to sweep")
		caches   = flag.String("caches", "all", "comma-separated cache names to run, or 'all'")
		cacheDir = flag.String("cache-dir", "", "optional dir to persist fetched witnesses (avoids re-fetching on reruns)")
		mode     = flag.String("mode", "canonical", "execution-witness mode: canonical|legacy")
		timeout  = flag.Duration("timeout", 180*time.Second, "per-RPC timeout")
		demo     = flag.Int("demo", 0, "run N synthetic Zipfian blocks instead of RPC (no endpoint needed)")
	)
	flag.Parse()

	// ---- choose the data source ----
	var src BlockSource
	var s0, e0 uint64
	if *demo > 0 {
		src = newSynthetic(1, 2_000_000, 4000)
		s0, e0 = 1, uint64(*demo)
		fmt.Printf("# demo mode: %d synthetic Zipfian blocks (~4000 accesses each)\n", *demo)
	} else {
		if *rpcURL == "" {
			fmt.Fprintln(os.Stderr, "error: -rpc is required (or use -demo N). Run with -h for help.")
			os.Exit(2)
		}
		client := NewRPCClient(*rpcURL, *timeout)
		var r BlockSource = &rpcSource{client: client, mode: *mode}
		if *cacheDir != "" {
			r = &fileCache{dir: *cacheDir, inner: r}
		}
		src = r
		s0, e0 = *start, *end
		if e0 == 0 {
			tip, err := client.BlockNumber()
			if err != nil {
				fatal("eth_blockNumber: %v", err)
			}
			e0 = tip
		}
		if s0 == 0 {
			s0 = e0
		}
		if s0 > e0 {
			fatal("start (%d) > end (%d)", s0, e0)
		}
	}

	// ---- load the trace once ----
	fmt.Printf("# loading blocks %d..%d\n", s0, e0)
	trace, err := LoadTrace(src, s0, e0, func(done, total uint64) {
		if done%50 == 0 || done == total {
			fmt.Fprintf(os.Stderr, "\r  loaded %d/%d blocks", done, total)
		}
	})
	fmt.Fprintln(os.Stderr)
	if err != nil {
		fatal("%v", err)
	}

	accesses := trace.Accesses()
	distinct := trace.Distinct()
	ceil := 0.0
	if accesses > 0 {
		ceil = float64(accesses-int64(distinct)) / float64(accesses)
	}
	fmt.Printf("# blocks=%d accesses=%d distinct_nodes=%d (compulsory floor) max_hit_rate=%.4f\n",
		len(trace), accesses, distinct, ceil)

	// ---- run the sweep ----
	caps := parseCaps(*capsStr)
	names := selectCaches(*caches)
	if len(names) == 0 {
		fatal("no caches selected; registered: %v", cacheNames())
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "cache\tcapacity\thit_rate\tmiss_rate\thits\tmisses\t%_of_max")
	for _, capN := range caps {
		for _, name := range names {
			m := Replay(registry[name](capN), trace)
			m.Capacity = capN
			pct := 0.0
			if ceil > 0 {
				pct = m.HitRate() / ceil * 100
			}
			fmt.Fprintf(w, "%s\t%d\t%.4f\t%.4f\t%d\t%d\t%.1f%%\n",
				name, capN, m.HitRate(), m.MissRate(), m.Hits, m.Misses, pct)
		}
	}
	w.Flush()
}

func parseCaps(s string) []int {
	var out []int
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		v, err := strconv.Atoi(p)
		if err != nil {
			fatal("bad capacity %q: %v", p, err)
		}
		out = append(out, v)
	}
	sort.Ints(out)
	return out
}

func selectCaches(s string) []string {
	if strings.TrimSpace(s) == "all" {
		return cacheNames()
	}
	var out []string
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, ok := registry[p]; !ok {
			fatal("unknown cache %q; registered: %v", p, cacheNames())
		}
		out = append(out, p)
	}
	return out
}

func fatal(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", a...)
	os.Exit(1)
}
