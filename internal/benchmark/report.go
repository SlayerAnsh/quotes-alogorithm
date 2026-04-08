package benchmark

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/slayeransh/quotes-alogorithm/pkg/graph"
	"github.com/slayeransh/quotes-alogorithm/pkg/pool"
)

// RunConfig holds all parameters used for a benchmark run.
type RunConfig struct {
	Algorithm string  `json:"algorithm"`
	Pools     int     `json:"pools"`
	Tokens    int     `json:"tokens"`
	BeamWidth int     `json:"beam_width"`
	MaxHops   int     `json:"max_hops"`
	Queries   int     `json:"queries"`
	Amount    float64 `json:"amount"`
	Seed      int64   `json:"seed"`
	MaxCPUs   int     `json:"max_cpus"`
	MaxMemory int64   `json:"max_memory_mb"`
	Debug     bool    `json:"debug"`
}

// WriteConfigJSON writes the run configuration as pretty-printed JSON.
func WriteConfigJSON(w io.Writer, cfg RunConfig) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(cfg)
}

// WriteGraphMD writes a markdown summary of the pool graph topology.
func WriteGraphMD(w io.Writer, g *graph.Graph, pools []*pool.Pool) {
	fmt.Fprintln(w, "# Graph Summary")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "- **Tokens**: %d\n", g.NumTokens())
	fmt.Fprintf(w, "- **Pools**: %d\n", g.NumPools())
	fmt.Fprintln(w)

	// Pool type breakdown.
	cpCount, ssCount := 0, 0
	for _, p := range pools {
		if p.Type == pool.StableSwap {
			ssCount++
		} else {
			cpCount++
		}
	}
	fmt.Fprintln(w, "## Pool Types")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "| Type | Count | Pct |\n")
	fmt.Fprintf(w, "|------|-------|-----|\n")
	total := len(pools)
	fmt.Fprintf(w, "| Constant Product | %d | %.1f%% |\n", cpCount, pct(cpCount, total))
	fmt.Fprintf(w, "| Stable Swap | %d | %.1f%% |\n", ssCount, pct(ssCount, total))
	fmt.Fprintln(w)

	// Token connectivity (top 20 most connected).
	fmt.Fprintln(w, "## Token Connectivity (Top 20)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Token | Pools | Avg Reserve |")
	fmt.Fprintln(w, "|-------|-------|-------------|")

	type tokenInfo struct {
		token      string
		poolCount  int
		avgReserve float64
	}
	var infos []tokenInfo
	for _, token := range g.Tokens {
		tokenPools := g.PoolsForToken(token)
		var totalReserve float64
		for _, p := range tokenPools {
			if p.Token1 == token {
				totalReserve += p.Reserve1
			} else {
				totalReserve += p.Reserve2
			}
		}
		avg := 0.0
		if len(tokenPools) > 0 {
			avg = totalReserve / float64(len(tokenPools))
		}
		infos = append(infos, tokenInfo{token, len(tokenPools), avg})
	}
	sort.Slice(infos, func(i, j int) bool {
		return infos[i].poolCount > infos[j].poolCount
	})
	limit := 20
	if len(infos) < limit {
		limit = len(infos)
	}
	for _, ti := range infos[:limit] {
		fmt.Fprintf(w, "| %s | %d | %.0f |\n", ti.token, ti.poolCount, ti.avgReserve)
	}
	fmt.Fprintln(w)

	// Connectivity distribution.
	fmt.Fprintln(w, "## Connectivity Distribution")
	fmt.Fprintln(w)
	buckets := map[string]int{
		"1-5":  0,
		"6-10": 0,
		"11-20": 0,
		"21-50": 0,
		"51+":  0,
	}
	for _, ti := range infos {
		switch {
		case ti.poolCount <= 5:
			buckets["1-5"]++
		case ti.poolCount <= 10:
			buckets["6-10"]++
		case ti.poolCount <= 20:
			buckets["11-20"]++
		case ti.poolCount <= 50:
			buckets["21-50"]++
		default:
			buckets["51+"]++
		}
	}
	fmt.Fprintln(w, "| Range | Tokens |")
	fmt.Fprintln(w, "|-------|--------|")
	for _, bucket := range []string{"1-5", "6-10", "11-20", "21-50", "51+"} {
		fmt.Fprintf(w, "| %s pools | %d |\n", bucket, buckets[bucket])
	}
}

// WriteResultMD writes benchmark results as a markdown file.
func WriteResultMD(w io.Writer, stats []*Stats, cfg RunConfig, duration time.Duration) {
	fmt.Fprintln(w, "# Benchmark Results")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "- **Algorithm**: %s\n", cfg.Algorithm)
	fmt.Fprintf(w, "- **Pools**: %d\n", cfg.Pools)
	fmt.Fprintf(w, "- **Tokens**: %d\n", cfg.Tokens)
	fmt.Fprintf(w, "- **Queries**: %d\n", cfg.Queries)
	fmt.Fprintf(w, "- **Amount**: %.2f\n", cfg.Amount)
	fmt.Fprintf(w, "- **Total Duration**: %s\n", duration)
	fmt.Fprintln(w)

	// Results table.
	fmt.Fprintln(w, "## Performance")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Metric | Value |")
	fmt.Fprintln(w, "|--------|-------|")
	for _, s := range stats {
		fmt.Fprintf(w, "| Algorithm | %s |\n", s.AlgorithmName)
		fmt.Fprintf(w, "| Queries | %d |\n", s.TotalQueries)
		fmt.Fprintf(w, "| Routes Found | %d/%d |\n", s.RoutesFound, s.TotalQueries)
		fmt.Fprintf(w, "| Avg Time | %s |\n", formatDuration(s.AvgDuration))
		fmt.Fprintf(w, "| P50 Time | %s |\n", formatDuration(s.P50Duration))
		fmt.Fprintf(w, "| P99 Time | %s |\n", formatDuration(s.P99Duration))
		fmt.Fprintf(w, "| Avg Hops | %.1f |\n", s.AvgHops)
		fmt.Fprintf(w, "| Avg Output | %.2f |\n", s.AvgAmountOut)
		fmt.Fprintf(w, "| Peak Memory | %.1f MB |\n", s.PeakMemoryMB)
		fmt.Fprintf(w, "| Total Alloc | %.1f MB |\n", s.TotalAllocMB)
		fmt.Fprintf(w, "| GC Runs | %d |\n", s.NumGC)
	}
	fmt.Fprintln(w)

	// Summary table for quick comparison (useful when multiple algos later).
	fmt.Fprintln(w, "## Summary Table")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Algorithm | Queries | Found | Avg Time | P50 | P99 | Avg Hops | Avg Output | Peak Mem | Alloc | GCs |")
	fmt.Fprintln(w, "|-----------|---------|-------|----------|-----|-----|----------|------------|----------|-------|-----|")
	for _, s := range stats {
		fmt.Fprintf(w, "| %s | %d | %d/%d | %s | %s | %s | %.1f | %.2f | %.1fMB | %.1fMB | %d |\n",
			s.AlgorithmName,
			s.TotalQueries,
			s.RoutesFound, s.TotalQueries,
			formatDuration(s.AvgDuration),
			formatDuration(s.P50Duration),
			formatDuration(s.P99Duration),
			s.AvgHops,
			s.AvgAmountOut,
			s.PeakMemoryMB,
			s.TotalAllocMB,
			s.NumGC,
		)
	}
}

// WriteDebugMD writes debug log content as a markdown file.
func WriteDebugMD(w io.Writer, debugLog string, cfg RunConfig) {
	fmt.Fprintln(w, "# Debug Log")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "- **Algorithm**: %s\n", cfg.Algorithm)
	fmt.Fprintf(w, "- **Beam Width**: %d\n", cfg.BeamWidth)
	fmt.Fprintf(w, "- **Max Hops**: %d\n", cfg.MaxHops)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "```")
	fmt.Fprint(w, debugLog)
	fmt.Fprintln(w, "```")
}

// PrintTable prints benchmark stats as an aligned table to stdout.
func PrintTable(w io.Writer, stats []*Stats) {
	headers := []string{"Algorithm", "Queries", "Found", "Avg Time", "P50", "P99", "Avg Hops", "Avg Output", "Peak Mem", "Alloc", "GCs"}
	widths := []int{15, 9, 7, 12, 12, 12, 10, 14, 10, 10, 5}

	for i, h := range headers {
		fmt.Fprintf(w, "%-*s", widths[i], h)
		if i < len(headers)-1 {
			fmt.Fprint(w, " | ")
		}
	}
	fmt.Fprintln(w)

	parts := make([]string, len(widths))
	for i, width := range widths {
		parts[i] = strings.Repeat("-", width)
	}
	fmt.Fprintln(w, strings.Join(parts, "-+-"))

	for _, s := range stats {
		fmt.Fprintf(w, "%-*s | ", widths[0], s.AlgorithmName)
		fmt.Fprintf(w, "%-*d | ", widths[1], s.TotalQueries)
		fmt.Fprintf(w, "%-*s | ", widths[2], fmt.Sprintf("%d/%d", s.RoutesFound, s.TotalQueries))
		fmt.Fprintf(w, "%-*s | ", widths[3], formatDuration(s.AvgDuration))
		fmt.Fprintf(w, "%-*s | ", widths[4], formatDuration(s.P50Duration))
		fmt.Fprintf(w, "%-*s | ", widths[5], formatDuration(s.P99Duration))
		fmt.Fprintf(w, "%-*s | ", widths[6], fmt.Sprintf("%.1f", s.AvgHops))
		fmt.Fprintf(w, "%-*s | ", widths[7], fmt.Sprintf("%.2f", s.AvgAmountOut))
		fmt.Fprintf(w, "%-*s | ", widths[8], fmt.Sprintf("%.1fMB", s.PeakMemoryMB))
		fmt.Fprintf(w, "%-*s | ", widths[9], fmt.Sprintf("%.1fMB", s.TotalAllocMB))
		fmt.Fprintf(w, "%-*d", widths[10], s.NumGC)
		fmt.Fprintln(w)
	}
}

func formatDuration(d interface{ Microseconds() int64 }) string {
	us := d.Microseconds()
	if us < 1000 {
		return fmt.Sprintf("%dus", us)
	}
	if us < 1_000_000 {
		return fmt.Sprintf("%.1fms", float64(us)/1000)
	}
	return fmt.Sprintf("%.2fs", float64(us)/1_000_000)
}

func pct(count, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(count) / float64(total) * 100
}
