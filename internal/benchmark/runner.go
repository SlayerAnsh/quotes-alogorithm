package benchmark

import (
	"math/rand"
	"runtime"
	"sort"
	"time"

	"github.com/slayeransh/quotes-alogorithm/pkg/algorithm"
	"github.com/slayeransh/quotes-alogorithm/pkg/graph"
	"github.com/slayeransh/quotes-alogorithm/pkg/route"
)

// Query represents a single routing query.
type Query struct {
	TokenIn  string
	TokenOut string
	AmountIn float64
}

// QueryResult holds the result of a single query execution.
type QueryResult struct {
	Route    *route.Route
	Duration time.Duration
	Found    bool
}

// QueryDetail holds per-query results including all found routes.
type QueryDetail struct {
	Query    Query
	Routes   []*route.Route
	Duration time.Duration
}

// Stats holds aggregated benchmark statistics.
type Stats struct {
	AlgorithmName string
	TotalQueries  int
	RoutesFound   int
	AvgDuration   time.Duration
	P50Duration   time.Duration
	P99Duration   time.Duration
	AvgHops       float64
	AvgAmountOut  float64
	PeakMemoryMB  float64
	TotalAllocMB  float64
	NumGC         uint32
}

// GenerateQueries creates random routing queries from the graph's token set.
func GenerateQueries(g *graph.Graph, numQueries int, amount float64, rng *rand.Rand) []Query {
	tokens := g.Tokens
	queries := make([]Query, numQueries)
	for i := range queries {
		from := tokens[rng.Intn(len(tokens))]
		to := tokens[rng.Intn(len(tokens))]
		for to == from {
			to = tokens[rng.Intn(len(tokens))]
		}
		queries[i] = Query{
			TokenIn:  from,
			TokenOut: to,
			AmountIn: amount,
		}
	}
	return queries
}

// Run executes all queries against a router and returns aggregated stats
// along with per-query details (including all found routes for multi-routers).
func Run(router algorithm.Router, g *graph.Graph, queries []Query) (*Stats, []QueryDetail) {
	// Let the router pre-compute graph caches before we start timing.
	if p, ok := router.(algorithm.Preparer); ok {
		p.Prepare(g)
	}

	multiRouter, isMulti := router.(algorithm.MultiRouter)

	// Force GC and capture baseline memory stats.
	runtime.GC()
	var memBefore runtime.MemStats
	runtime.ReadMemStats(&memBefore)

	results := make([]QueryResult, len(queries))
	details := make([]QueryDetail, len(queries))

	for i, q := range queries {
		start := time.Now()

		var routes []*route.Route
		if isMulti {
			routes = multiRouter.FindTopRoutes(g, q.TokenIn, q.TokenOut, q.AmountIn)
		} else {
			r, err := router.FindBestRoute(g, q.TokenIn, q.TokenOut, q.AmountIn)
			if err == nil && r != nil {
				routes = []*route.Route{r}
			}
		}

		elapsed := time.Since(start)

		details[i] = QueryDetail{
			Query:    q,
			Routes:   routes,
			Duration: elapsed,
		}

		var best *route.Route
		if len(routes) > 0 {
			best = routes[0]
		}
		results[i] = QueryResult{
			Route:    best,
			Duration: elapsed,
			Found:    best != nil,
		}
	}

	var memAfter runtime.MemStats
	runtime.ReadMemStats(&memAfter)

	stats := computeStats(router.Name(), results)
	stats.PeakMemoryMB = float64(memAfter.Sys) / (1024 * 1024)
	stats.TotalAllocMB = float64(memAfter.TotalAlloc-memBefore.TotalAlloc) / (1024 * 1024)
	stats.NumGC = memAfter.NumGC - memBefore.NumGC
	return stats, details
}

func computeStats(name string, results []QueryResult) *Stats {
	s := &Stats{
		AlgorithmName: name,
		TotalQueries:  len(results),
	}

	if len(results) == 0 {
		return s
	}

	durations := make([]time.Duration, len(results))
	var totalDuration time.Duration
	var totalHops int
	var totalAmountOut float64

	for i, r := range results {
		durations[i] = r.Duration
		totalDuration += r.Duration

		if r.Found {
			s.RoutesFound++
			totalHops += r.Route.Hops()
			totalAmountOut += r.Route.AmountOut
		}
	}

	s.AvgDuration = totalDuration / time.Duration(len(results))

	sort.Slice(durations, func(i, j int) bool {
		return durations[i] < durations[j]
	})
	s.P50Duration = percentile(durations, 50)
	s.P99Duration = percentile(durations, 99)

	if s.RoutesFound > 0 {
		s.AvgHops = float64(totalHops) / float64(s.RoutesFound)
		s.AvgAmountOut = totalAmountOut / float64(s.RoutesFound)
	}

	return s
}

func percentile(sorted []time.Duration, pct int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := (pct * len(sorted)) / 100
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}
