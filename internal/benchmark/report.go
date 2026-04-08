package benchmark

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// PrintTable prints benchmark stats as an aligned table.
func PrintTable(w io.Writer, stats []*Stats) {
	// Header
	headers := []string{"Algorithm", "Queries", "Found", "Avg Time", "P50", "P99", "Avg Hops", "Avg Output", "Peak Mem", "Alloc", "GCs"}
	widths := []int{15, 9, 7, 12, 12, 12, 10, 14, 10, 10, 5}

	// Print header
	for i, h := range headers {
		fmt.Fprintf(w, "%-*s", widths[i], h)
		if i < len(headers)-1 {
			fmt.Fprint(w, " | ")
		}
	}
	fmt.Fprintln(w)

	// Print separator
	parts := make([]string, len(widths))
	for i, width := range widths {
		parts[i] = strings.Repeat("-", width)
	}
	fmt.Fprintln(w, strings.Join(parts, "-+-"))

	// Print rows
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

// PrintJSON prints benchmark stats as JSON.
func PrintJSON(w io.Writer, stats []*Stats) error {
	type jsonStats struct {
		Algorithm    string  `json:"algorithm"`
		TotalQueries int     `json:"total_queries"`
		RoutesFound  int     `json:"routes_found"`
		AvgTimeUs    float64 `json:"avg_time_us"`
		P50TimeUs    float64 `json:"p50_time_us"`
		P99TimeUs    float64 `json:"p99_time_us"`
		AvgHops      float64 `json:"avg_hops"`
		AvgAmountOut float64 `json:"avg_amount_out"`
		PeakMemoryMB float64 `json:"peak_memory_mb"`
		TotalAllocMB float64 `json:"total_alloc_mb"`
		NumGC        uint32  `json:"num_gc"`
	}

	out := make([]jsonStats, len(stats))
	for i, s := range stats {
		out[i] = jsonStats{
			Algorithm:    s.AlgorithmName,
			TotalQueries: s.TotalQueries,
			RoutesFound:  s.RoutesFound,
			AvgTimeUs:    float64(s.AvgDuration.Microseconds()),
			P50TimeUs:    float64(s.P50Duration.Microseconds()),
			P99TimeUs:    float64(s.P99Duration.Microseconds()),
			AvgHops:      s.AvgHops,
			AvgAmountOut: s.AvgAmountOut,
			PeakMemoryMB: s.PeakMemoryMB,
			TotalAllocMB: s.TotalAllocMB,
			NumGC:        s.NumGC,
		}
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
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
