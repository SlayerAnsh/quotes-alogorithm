package dfs

import (
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/slayeransh/quotes-alogorithm/pkg/algorithm"
	"github.com/slayeransh/quotes-alogorithm/pkg/graph"
	"github.com/slayeransh/quotes-alogorithm/pkg/pool"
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

// neighbor is a pre-computed expansion option for a token.
type neighbor struct {
	pool     *pool.Pool
	outToken string
}

// DFS implements a depth-first search routing algorithm that finds
// the top N routes with maximum depth D.
type DFS struct {
	config Config
	debug  bool
	log    *log.Logger

	// Pre-computed neighbor table: token -> expansion options.
	// Built once in Prepare(), reused across all queries.
	neighbors map[string][]neighbor
	// Token-to-index mapping for bitset-based visited tracking.
	tokenIndex map[string]int
	numTokens  int

	// Reusable per-query state to avoid allocations.
	visited []bool      // bitset reused across queries, reset before each
	stack   []route.Step // step stack reused via append/truncate
}

// New creates a new DFS router with the given config.
func New(cfg Config) *DFS {
	return &DFS{
		config: cfg,
		debug:  cfg.Logger != nil,
		log:    cfg.Logger,
	}
}

// Prepare pre-computes the neighbor expansion table from the graph.
// Called once before the benchmark query loop.
func (d *DFS) Prepare(g *graph.Graph) {
	d.neighbors = make(map[string][]neighbor, len(g.Tokens))
	d.tokenIndex = make(map[string]int, len(g.Tokens))

	for i, t := range g.Tokens {
		d.tokenIndex[t] = i
	}
	d.numTokens = len(g.Tokens)

	for _, token := range g.Tokens {
		pools := g.PoolsForToken(token)
		nbrs := make([]neighbor, 0, len(pools))
		for _, p := range pools {
			out, err := p.OtherToken(token)
			if err != nil {
				continue
			}
			nbrs = append(nbrs, neighbor{pool: p, outToken: out})
		}
		d.neighbors[token] = nbrs
	}

	// Pre-allocate reusable state.
	d.visited = make([]bool, d.numTokens)
	d.stack = make([]route.Step, 0, d.config.MaxDepth)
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
func (d *DFS) FindBestRoute(g *graph.Graph, tokenIn, tokenOut string, amountIn float64) (*route.Route, error) {
	routes := d.FindTopRoutes(g, tokenIn, tokenOut, amountIn)
	if len(routes) == 0 {
		return nil, fmt.Errorf("no route found from %s to %s", tokenIn, tokenOut)
	}
	return routes[0], nil
}

// FindTopRoutes finds up to TopN best routes from tokenIn to tokenOut using DFS.
func (d *DFS) FindTopRoutes(g *graph.Graph, tokenIn, tokenOut string, amountIn float64) []*route.Route {
	if tokenIn == tokenOut {
		return nil
	}

	// Lazy init if Prepare wasn't called.
	if d.neighbors == nil {
		d.Prepare(g)
	}

	d.logf("=== Query: %s -> %s, amount=%.2f, top_n=%d, max_depth=%d ===",
		tokenIn, tokenOut, amountIn, d.config.TopN, d.config.MaxDepth)

	// Reset reusable visited bitset.
	for i := range d.visited {
		d.visited[i] = false
	}
	d.visited[d.tokenIndex[tokenIn]] = true

	// Reset step stack.
	d.stack = d.stack[:0]

	var allRoutes []*route.Route
	d.search(tokenIn, tokenOut, amountIn, amountIn, &allRoutes, 0)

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

// search performs recursive DFS using pre-computed neighbors and reusable state.
func (d *DFS) search(
	currentToken, targetToken string,
	originalAmount, currentAmount float64,
	results *[]*route.Route,
	depth int,
) {
	if depth >= d.config.MaxDepth {
		return
	}

	nbrs := d.neighbors[currentToken]
	d.logf("%sDFS at %s (depth=%d, amount=%.2f): %d neighbor(s)",
		indent(depth), currentToken, depth, currentAmount, len(nbrs))

	for _, n := range nbrs {
		outIdx := d.tokenIndex[n.outToken]

		// Cycle prevention via bitset.
		if d.visited[outIdx] {
			continue
		}

		out, _, err := n.pool.AmountOut(currentToken, currentAmount)
		if err != nil || out <= 0 {
			continue
		}

		step := route.Step{
			Pool:      n.pool,
			TokenIn:   currentToken,
			TokenOut:  n.outToken,
			AmountIn:  currentAmount,
			AmountOut: out,
		}

		// Push step onto shared stack.
		d.stack = append(d.stack, step)

		if n.outToken == targetToken {
			// Snapshot the current stack into a new route.
			steps := make([]route.Step, len(d.stack))
			copy(steps, d.stack)
			*results = append(*results, &route.Route{
				Steps:     steps,
				AmountIn:  originalAmount,
				AmountOut: out,
			})
			d.logf("%s  -> FOUND route via %s (%s), amount_out=%.2f",
				indent(depth), n.pool.ID, n.pool.Type, out)
		} else {
			// Continue DFS deeper.
			d.visited[outIdx] = true
			d.search(n.outToken, targetToken, originalAmount, out, results, depth+1)
			d.visited[outIdx] = false
		}

		// Pop step from stack.
		d.stack = d.stack[:len(d.stack)-1]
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
