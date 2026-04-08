package dfs

import (
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/slayeransh/quotes-alogorithm/pkg/algorithm"
	"github.com/slayeransh/quotes-alogorithm/pkg/graph"
	"github.com/slayeransh/quotes-alogorithm/pkg/route"
)

// Config holds DFS routing parameters.
type Config struct {
	MaxDepth int         // maximum number of hops (depth) to explore
	TopN     int         // number of top routes to return
	Logger   *log.Logger // optional debug logger; nil disables debug output
}

// DefaultConfig returns a default DFS configuration.
func DefaultConfig() Config {
	return Config{
		MaxDepth: 4,
		TopN:     5,
	}
}

// DFS implements a depth-first search routing algorithm that finds
// the top N routes with maximum depth D.
type DFS struct {
	config Config
	debug  bool
	log    *log.Logger
}

// New creates a new DFS router with the given config.
func New(cfg Config) *DFS {
	return &DFS{
		config: cfg,
		debug:  cfg.Logger != nil,
		log:    cfg.Logger,
	}
}

func (d *DFS) logf(format string, args ...interface{}) {
	if d.debug {
		d.log.Printf(format, args...)
	}
}

// Name returns the algorithm name.
func (d *DFS) Name() string {
	return fmt.Sprintf("dfs(n=%d,d=%d)", d.config.TopN, d.config.MaxDepth)
}

// FindBestRoute finds the single best route from tokenIn to tokenOut using DFS.
// Internally explores all paths up to MaxDepth and returns the one with the highest output.
func (d *DFS) FindBestRoute(g *graph.Graph, tokenIn, tokenOut string, amountIn float64) (*route.Route, error) {
	routes := d.FindTopRoutes(g, tokenIn, tokenOut, amountIn)
	if len(routes) == 0 {
		return nil, fmt.Errorf("no route found from %s to %s", tokenIn, tokenOut)
	}
	return routes[0], nil
}

// FindTopRoutes finds up to TopN best routes from tokenIn to tokenOut using DFS.
// It explores all paths up to MaxDepth hops and returns them sorted by output amount descending.
func (d *DFS) FindTopRoutes(g *graph.Graph, tokenIn, tokenOut string, amountIn float64) []*route.Route {
	if tokenIn == tokenOut {
		return nil
	}

	d.logf("=== Query: %s -> %s, amount=%.2f, top_n=%d, max_depth=%d ===",
		tokenIn, tokenOut, amountIn, d.config.TopN, d.config.MaxDepth)

	visited := make(map[string]bool)
	visited[tokenIn] = true

	var allRoutes []*route.Route
	d.search(g, tokenIn, tokenOut, amountIn, amountIn, nil, visited, &allRoutes, 0)

	// Sort by amount out descending.
	sort.Slice(allRoutes, func(i, j int) bool {
		return allRoutes[i].AmountOut > allRoutes[j].AmountOut
	})

	// Keep top N.
	if len(allRoutes) > d.config.TopN {
		allRoutes = allRoutes[:d.config.TopN]
	}

	d.logf("  Total routes found: %d (returning top %d)", len(allRoutes), min(len(allRoutes), d.config.TopN))
	for i, r := range allRoutes {
		d.logf("  [%d] %s, hops=%d, amount_out=%.2f", i+1, routePath(r), r.Hops(), r.AmountOut)
	}

	return allRoutes
}

// search performs recursive DFS from currentToken toward targetToken.
func (d *DFS) search(
	g *graph.Graph,
	currentToken, targetToken string,
	originalAmount, currentAmount float64,
	steps []route.Step,
	visited map[string]bool,
	results *[]*route.Route,
	depth int,
) {
	if depth >= d.config.MaxDepth {
		return
	}

	pools := g.PoolsForToken(currentToken)
	d.logf("%sDFS at %s (depth=%d, amount=%.2f): %d pool(s)",
		indent(depth), currentToken, depth, currentAmount, len(pools))

	for _, p := range pools {
		outToken, err := p.OtherToken(currentToken)
		if err != nil {
			continue
		}

		// Cycle prevention.
		if visited[outToken] {
			continue
		}

		out, _, err := p.AmountOut(currentToken, currentAmount)
		if err != nil || out <= 0 {
			continue
		}

		step := route.Step{
			Pool:      p,
			TokenIn:   currentToken,
			TokenOut:  outToken,
			AmountIn:  currentAmount,
			AmountOut: out,
		}

		newSteps := make([]route.Step, len(steps)+1)
		copy(newSteps, steps)
		newSteps[len(steps)] = step

		if outToken == targetToken {
			*results = append(*results, &route.Route{
				Steps:     newSteps,
				AmountIn:  originalAmount,
				AmountOut: out,
			})
			d.logf("%s  -> FOUND route via %s (%s), amount_out=%.2f",
				indent(depth), p.ID, p.Type, out)
			continue
		}

		// Continue DFS deeper.
		visited[outToken] = true
		d.search(g, outToken, targetToken, originalAmount, out, newSteps, visited, results, depth+1)
		delete(visited, outToken)
	}
}

func indent(depth int) string {
	return strings.Repeat("    ", depth+1)
}

func routePath(r *route.Route) string {
	if len(r.Steps) == 0 {
		return ""
	}
	tokens := []string{r.Steps[0].TokenIn}
	for _, s := range r.Steps {
		tokens = append(tokens, s.TokenOut)
	}
	return strings.Join(tokens, " -> ")
}

func init() {
	algorithm.Register("dfs", func() algorithm.Router {
		return New(DefaultConfig())
	})
}
