package beam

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

// Config holds beam search parameters.
type Config struct {
	BeamWidth int         // number of top paths to keep at each level
	MaxHops   int         // maximum number of hops in a route
	TopN      int         // number of top routes to return (0 = use BeamWidth)
	Logger    *log.Logger // optional debug logger; nil disables debug output
}

// DefaultConfig returns a default beam search configuration.
func DefaultConfig() Config {
	return Config{
		BeamWidth: 5,
		MaxHops:   4,
		TopN:      5,
	}
}

// neighbor is a pre-computed expansion option for a token.
type neighbor struct {
	pool     *pool.Pool
	outToken string
}

// BeamSearch implements the beam search routing algorithm.
type BeamSearch struct {
	config Config
	debug  bool
	log    *log.Logger

	// Pre-computed neighbor table: token -> expansion options.
	// Built once in Prepare(), reused across all queries.
	neighbors map[string][]neighbor
	// Token-to-index mapping for bitset-based visited tracking.
	tokenIndex map[string]int
	numTokens  int
}

// New creates a new BeamSearch router with the given config.
func New(cfg Config) *BeamSearch {
	return &BeamSearch{
		config: cfg,
		debug:  cfg.Logger != nil,
		log:    cfg.Logger,
	}
}

// Prepare pre-computes the neighbor expansion table from the graph.
// Called once before the benchmark query loop.
func (bs *BeamSearch) Prepare(g *graph.Graph) {
	bs.neighbors = make(map[string][]neighbor, len(g.Tokens))
	bs.tokenIndex = make(map[string]int, len(g.Tokens))

	for i, t := range g.Tokens {
		bs.tokenIndex[t] = i
	}
	bs.numTokens = len(g.Tokens)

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
		bs.neighbors[token] = nbrs
	}
}

func (bs *BeamSearch) logf(format string, args ...interface{}) {
	if bs.debug {
		bs.log.Printf(format, args...)
	}
}

// Name returns the algorithm name.
func (bs *BeamSearch) Name() string {
	return fmt.Sprintf("beam(k=%d)", bs.config.BeamWidth)
}

// beam represents a partial path being explored.
type beam struct {
	currentToken string
	amountOut    float64
	steps        []route.Step
	visited      []bool // bitset indexed by tokenIndex
}

// FindBestRoute finds the best route from tokenIn to tokenOut using beam search.
func (bs *BeamSearch) FindBestRoute(g *graph.Graph, tokenIn, tokenOut string, amountIn float64) (*route.Route, error) {
	routes := bs.FindTopRoutes(g, tokenIn, tokenOut, amountIn)
	if len(routes) == 0 {
		return nil, fmt.Errorf("no route found from %s to %s", tokenIn, tokenOut)
	}
	return routes[0], nil
}

// FindTopRoutes finds up to TopN best routes from tokenIn to tokenOut using beam search.
func (bs *BeamSearch) FindTopRoutes(g *graph.Graph, tokenIn, tokenOut string, amountIn float64) []*route.Route {
	if tokenIn == tokenOut {
		return nil
	}

	// Lazy init if Prepare wasn't called.
	if bs.neighbors == nil {
		bs.Prepare(g)
	}

	topN := bs.config.TopN
	if topN <= 0 {
		topN = bs.config.BeamWidth
	}

	bs.logf("=== Query: %s -> %s, amount=%.2f, beam_width=%d, max_hops=%d, top_n=%d ===",
		tokenIn, tokenOut, amountIn, bs.config.BeamWidth, bs.config.MaxHops, topN)

	// Initialize with a single beam at the source token.
	initVisited := make([]bool, bs.numTokens)
	initVisited[bs.tokenIndex[tokenIn]] = true

	beams := []beam{
		{
			currentToken: tokenIn,
			amountOut:    amountIn,
			steps:        nil,
			visited:      initVisited,
		},
	}

	var completedRoutes []*route.Route

	for hop := 0; hop < bs.config.MaxHops; hop++ {
		var candidates []beam
		expanded := 0
		skippedCycles := 0
		completedThisHop := 0

		bs.logf("  Hop %d: expanding %d beam(s)", hop+1, len(beams))

		for _, b := range beams {
			nbrs := bs.neighbors[b.currentToken]
			bs.logf("    Beam at %s (amount=%.2f): %d neighbor(s) available",
				b.currentToken, b.amountOut, len(nbrs))

			for _, n := range nbrs {
				outIdx := bs.tokenIndex[n.outToken]

				// Cycle prevention via bitset.
				if b.visited[outIdx] {
					skippedCycles++
					continue
				}

				out, _, err := n.pool.AmountOut(b.currentToken, b.amountOut)
				if err != nil || out <= 0 {
					continue
				}

				expanded++

				step := route.Step{
					Pool:      n.pool,
					TokenIn:   b.currentToken,
					TokenOut:  n.outToken,
					AmountIn:  b.amountOut,
					AmountOut: out,
				}

				newSteps := make([]route.Step, len(b.steps)+1)
				copy(newSteps, b.steps)
				newSteps[len(b.steps)] = step

				if n.outToken == tokenOut {
					completedThisHop++
					completedRoutes = append(completedRoutes, &route.Route{
						Steps:     newSteps,
						AmountIn:  amountIn,
						AmountOut: out,
					})
					bs.logf("      -> FOUND route via %s (%s), amount_out=%.2f",
						n.pool.ID, n.pool.Type, out)
				} else {
					// Copy visited bitset for the new beam.
					newVisited := make([]bool, bs.numTokens)
					copy(newVisited, b.visited)
					newVisited[outIdx] = true

					candidates = append(candidates, beam{
						currentToken: n.outToken,
						amountOut:    out,
						steps:        newSteps,
						visited:      newVisited,
					})
				}
			}
		}

		// Sort candidates by amount out descending and keep top-k.
		sort.Slice(candidates, func(i, j int) bool {
			return candidates[i].amountOut > candidates[j].amountOut
		})

		pruned := 0
		if len(candidates) > bs.config.BeamWidth {
			pruned = len(candidates) - bs.config.BeamWidth
			candidates = candidates[:bs.config.BeamWidth]
		}

		bs.logf("  Hop %d summary: expanded=%d, cycles_skipped=%d, completed=%d, candidates=%d, pruned=%d",
			hop+1, expanded, skippedCycles, completedThisHop, len(candidates), pruned)

		if bs.debug && len(candidates) > 0 {
			bs.logf("  Surviving beams:")
			for i, c := range candidates {
				path := beamPath(tokenIn, c)
				bs.logf("    [%d] %s -> amount=%.2f", i+1, path, c.amountOut)
			}
		}

		beams = candidates

		if len(beams) == 0 {
			bs.logf("  No more candidates, stopping search")
			break
		}
	}

	// Sort completed routes by output descending and keep top N.
	sort.Slice(completedRoutes, func(i, j int) bool {
		return completedRoutes[i].AmountOut > completedRoutes[j].AmountOut
	})
	if len(completedRoutes) > topN {
		completedRoutes = completedRoutes[:topN]
	}

	bs.logf("  Result: %d route(s) returned", len(completedRoutes))
	for i, r := range completedRoutes {
		bs.logf("  [%d] %d hops, amount_out=%.2f, path=%s",
			i+1, r.Hops(), r.AmountOut, routePath(r))
	}

	return completedRoutes
}

func beamPath(startToken string, b beam) string {
	tokens := []string{startToken}
	for _, s := range b.steps {
		tokens = append(tokens, s.TokenOut)
	}
	tokens = append(tokens, b.currentToken)
	// Deduplicate the last token if it already matches.
	if len(tokens) >= 2 && tokens[len(tokens)-1] == tokens[len(tokens)-2] {
		tokens = tokens[:len(tokens)-1]
	}
	return strings.Join(tokens, " -> ")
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
	algorithm.Register("beam", func() algorithm.Router {
		return New(DefaultConfig())
	})
}
