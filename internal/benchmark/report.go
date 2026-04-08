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
	"github.com/slayeransh/quotes-alogorithm/pkg/route"
)

// RunConfig holds all parameters used for a benchmark run.
type RunConfig struct {
	Algorithm string  `json:"algorithm"`
	Pools     int     `json:"pools"`
	Tokens    int     `json:"tokens"`
	BeamWidth int     `json:"beam_width"`
	MaxHops   int     `json:"max_hops"`
	TopN      int     `json:"top_n"`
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

// WriteGraphMD writes a Mermaid graph of the full pool topology with liquidity on edges.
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
	total := len(pools)
	fmt.Fprintln(w, "| Type | Count | Pct |")
	fmt.Fprintln(w, "|------|-------|-----|")
	fmt.Fprintf(w, "| Constant Product | %d | %.1f%% |\n", cpCount, pct(cpCount, total))
	fmt.Fprintf(w, "| Stable Swap | %d | %.1f%% |\n", ssCount, pct(ssCount, total))
	fmt.Fprintln(w)

	// Mermaid graph.
	fmt.Fprintln(w, "## Topology")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "```mermaid")
	fmt.Fprintln(w, "graph LR")

	// Sort tokens for stable output.
	sortedTokens := make([]string, len(g.Tokens))
	copy(sortedTokens, g.Tokens)
	sort.Strings(sortedTokens)

	for _, t := range sortedTokens {
		fmt.Fprintf(w, "    %s(%s)\n", t, t)
	}
	fmt.Fprintln(w)

	for _, p := range pools {
		label := formatLiquidity(p.Reserve1, p.Reserve2, p.Type)
		if p.Type == pool.StableSwap {
			// Thick edge for stable pools.
			fmt.Fprintf(w, "    %s === |%s| %s\n", p.Token1, label, p.Token2)
		} else {
			fmt.Fprintf(w, "    %s --- |%s| %s\n", p.Token1, label, p.Token2)
		}
	}

	fmt.Fprintln(w, "```")
	fmt.Fprintln(w)

	// Connectivity table.
	fmt.Fprintln(w, "## Token Connectivity")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Token | Pools | Avg Reserve |")
	fmt.Fprintln(w, "|-------|-------|-------------|")

	type tokenInfo struct {
		token      string
		poolCount  int
		avgReserve float64
	}
	var infos []tokenInfo
	for _, token := range sortedTokens {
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
	for _, ti := range infos {
		fmt.Fprintf(w, "| %s | %d | %s |\n", ti.token, ti.poolCount, formatAmount(ti.avgReserve))
	}
}

// formatLiquidity formats edge label with reserves and pool type.
func formatLiquidity(r1, r2 float64, pt pool.PoolType) string {
	tag := "CP"
	if pt == pool.StableSwap {
		tag = "SS"
	}
	return fmt.Sprintf("%s: %s / %s", tag, formatAmount(r1), formatAmount(r2))
}

// formatAmount formats large numbers with K/M suffixes.
func formatAmount(v float64) string {
	switch {
	case v >= 1_000_000:
		return fmt.Sprintf("%.1fM", v/1_000_000)
	case v >= 1_000:
		return fmt.Sprintf("%.0fK", v/1_000)
	default:
		return fmt.Sprintf("%.0f", v)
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

// WriteResponseMD writes per-query route details as a markdown file.
func WriteResponseMD(w io.Writer, details []QueryDetail, algoName string) {
	fmt.Fprintln(w, "# Query Responses")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "- **Algorithm**: %s\n", algoName)
	fmt.Fprintf(w, "- **Total Queries**: %d\n", len(details))
	fmt.Fprintln(w)

	for i, d := range details {
		fmt.Fprintf(w, "## Query %d: %s -> %s (%.2f)\n", i+1, d.Query.TokenIn, d.Query.TokenOut, d.Query.AmountIn)
		fmt.Fprintln(w)

		if len(d.Routes) == 0 {
			fmt.Fprintln(w, "*No route found*")
			fmt.Fprintln(w)
			fmt.Fprintln(w, "---")
			fmt.Fprintln(w)
			continue
		}

		fmt.Fprintf(w, "**Found %d route(s)** in %s\n", len(d.Routes), formatDuration(d.Duration))
		fmt.Fprintln(w)
		fmt.Fprintln(w, "| Rank | Output | Hops | Path |")
		fmt.Fprintln(w, "|------|--------|------|------|")

		for j, r := range d.Routes {
			path := formatRoutePath(r)
			fmt.Fprintf(w, "| %d | %.2f | %d | %s |\n", j+1, r.AmountOut, r.Hops(), path)
		}

		fmt.Fprintln(w)
		fmt.Fprintln(w, "---")
		fmt.Fprintln(w)
	}
}

func formatRoutePath(r *route.Route) string {
	if len(r.Steps) == 0 {
		return ""
	}
	tokens := []string{r.Steps[0].TokenIn}
	for _, s := range r.Steps {
		tokens = append(tokens, s.TokenOut)
	}
	return strings.Join(tokens, " -> ")
}

// WriteDebugMD writes debug log content as a markdown file.
func WriteDebugMD(w io.Writer, debugLog string, cfg RunConfig) {
	fmt.Fprintln(w, "# Debug Log")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "- **Algorithm**: %s\n", cfg.Algorithm)
	fmt.Fprintf(w, "- **Max Hops**: %d\n", cfg.MaxHops)
	switch cfg.Algorithm {
	case "beam":
		fmt.Fprintf(w, "- **Beam Width**: %d\n", cfg.BeamWidth)
	case "dfs":
		fmt.Fprintf(w, "- **Top N**: %d\n", cfg.TopN)
	}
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
