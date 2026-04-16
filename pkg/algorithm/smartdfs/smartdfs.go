package smartdfs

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

// Config holds SmartDFS routing parameters.
type Config struct {
	MaxDepth int         // maximum number of hops (depth) to explore
	TopN     int         // number of top routes to return
	Logger   *log.Logger // optional debug logger; nil disables debug output
}

// DefaultConfig returns a default SmartDFS configuration.
func DefaultConfig() Config {
	return Config{
		MaxDepth: 4,
		TopN:     5,
	}
}

type neighbor struct {
	pool       *pool.Pool
	outToken   string
	outIdx     int     // pre-resolved token index
	ratio      float64 // reserveOut / reserveIn
	reserveOut float64
}

// SmartDFS implements a branch-and-bound DFS routing algorithm.
// It guarantees finding the same optimal top-N routes as exhaustive DFS
// while pruning provably suboptimal branches using:
//  1. Reachability pruning: skip neighbors that can't reach the target in remaining hops
//  2. Sorted neighbor exploration: explore highest-ratio pools first to find good routes early
//  3. Threshold pruning: skip recording routes worse than the N-th best found so far
type SmartDFS struct {
	config Config
	debug  bool
	log    *log.Logger

	neighbors  map[string][]neighbor
	tokenIndex map[string]int
	numTokens  int

	// minHops[from][to] = minimum hops to reach 'to' from 'from'.
	// Values > maxDepth mean unreachable within depth limit.
	// Used to prune branches where the target is unreachable in remaining hops.
	minHops [][]int

	// Reusable per-query state.
	visited []bool
	stack   []route.Step

	// Per-query pruning state.
	completed []*route.Route
	threshold float64
	pruned    int
	targetIdx int // pre-resolved target token index for the current query
}

// New creates a new SmartDFS router with the given config.
func New(cfg Config) *SmartDFS {
	return &SmartDFS{
		config: cfg,
		debug:  cfg.Logger != nil,
		log:    cfg.Logger,
	}
}

// Prepare pre-computes neighbor tables, sorts by ratio, and builds
// the all-pairs minimum hop distance matrix for reachability pruning.
func (s *SmartDFS) Prepare(g *graph.Graph) {
	s.tokenIndex = make(map[string]int, len(g.Tokens))
	for i, t := range g.Tokens {
		s.tokenIndex[t] = i
	}
	s.numTokens = len(g.Tokens)

	// Build neighbor table sorted by ratio descending.
	s.neighbors = make(map[string][]neighbor, len(g.Tokens))
	for _, token := range g.Tokens {
		pools := g.PoolsForToken(token)
		nbrs := make([]neighbor, 0, len(pools))
		for _, p := range pools {
			outToken, err := p.OtherToken(token)
			if err != nil {
				continue
			}
			var reserveIn, reserveOut float64
			if p.Token1 == token {
				reserveIn, reserveOut = p.Reserve1, p.Reserve2
			} else {
				reserveIn, reserveOut = p.Reserve2, p.Reserve1
			}
			ratio := 0.0
			if reserveIn > 0 {
				ratio = reserveOut / reserveIn
			}
			nbrs = append(nbrs, neighbor{
				pool:       p,
				outToken:   outToken,
				outIdx:     s.tokenIndex[outToken],
				ratio:      ratio,
				reserveOut: reserveOut,
			})
		}
		sort.Slice(nbrs, func(i, j int) bool {
			return nbrs[i].ratio > nbrs[j].ratio
		})
		s.neighbors[token] = nbrs
	}

	// Precompute all-pairs minimum hop distance via BFS from each token.
	// minHops[from][to] = shortest path in hops (ignoring amounts).
	// Used to prune: if minHops[neighbor][target] > remaining-1, skip that neighbor.
	unreachable := s.config.MaxDepth + 1
	s.minHops = make([][]int, s.numTokens)
	for i := range s.minHops {
		s.minHops[i] = make([]int, s.numTokens)
		for j := range s.minHops[i] {
			s.minHops[i][j] = unreachable
		}
		s.minHops[i][i] = 0
	}

	for srcIdx := range g.Tokens {
		// BFS from this token, limited to maxDepth hops.
		queue := []int{srcIdx}
		for hop := 1; hop <= s.config.MaxDepth && len(queue) > 0; hop++ {
			var next []int
			for _, tIdx := range queue {
				t := g.Tokens[tIdx]
				for _, n := range s.neighbors[t] {
					if s.minHops[srcIdx][n.outIdx] > hop {
						s.minHops[srcIdx][n.outIdx] = hop
						next = append(next, n.outIdx)
					}
				}
			}
			queue = next
		}
	}

	// Allocate reusable state.
	s.visited = make([]bool, s.numTokens)
	s.stack = make([]route.Step, 0, s.config.MaxDepth)
}

func (s *SmartDFS) logf(format string, args ...interface{}) {
	if s.debug {
		s.log.Printf(format, args...)
	}
}

// Name returns the algorithm name.
func (s *SmartDFS) Name() string {
	return fmt.Sprintf("smartdfs(n=%d,d=%d)", s.config.TopN, s.config.MaxDepth)
}

// FindBestRoute returns the single best route.
func (s *SmartDFS) FindBestRoute(g *graph.Graph, tokenIn, tokenOut string, amountIn float64) (*route.Route, error) {
	routes := s.FindTopRoutes(g, tokenIn, tokenOut, amountIn)
	if len(routes) == 0 {
		return nil, fmt.Errorf("no route found from %s to %s", tokenIn, tokenOut)
	}
	return routes[0], nil
}

// FindTopRoutes finds up to TopN best routes using branch-and-bound DFS.
func (s *SmartDFS) FindTopRoutes(g *graph.Graph, tokenIn, tokenOut string, amountIn float64) []*route.Route {
	if tokenIn == tokenOut {
		return nil
	}

	if s.neighbors == nil {
		s.Prepare(g)
	}

	s.logf("=== Query: %s -> %s, amount=%.2f, top_n=%d, max_depth=%d ===",
		tokenIn, tokenOut, amountIn, s.config.TopN, s.config.MaxDepth)

	// Reset per-query state.
	for i := range s.visited {
		s.visited[i] = false
	}
	s.visited[s.tokenIndex[tokenIn]] = true
	s.stack = s.stack[:0]
	s.completed = s.completed[:0]
	s.threshold = 0
	s.pruned = 0
	s.targetIdx = s.tokenIndex[tokenOut]

	s.search(tokenIn, tokenOut, amountIn, amountIn, 0)

	sort.Slice(s.completed, func(i, j int) bool {
		return s.completed[i].AmountOut > s.completed[j].AmountOut
	})

	if len(s.completed) > s.config.TopN {
		s.completed = s.completed[:s.config.TopN]
	}

	s.logf("  Total routes found: %d (returning top %d), branches pruned: %d",
		len(s.completed), min(len(s.completed), s.config.TopN), s.pruned)
	for i, r := range s.completed {
		s.logf("  [%d] %s, hops=%d, amount_out=%.2f", i+1, routePath(r), r.Hops(), r.AmountOut)
	}

	result := make([]*route.Route, len(s.completed))
	copy(result, s.completed)
	return result
}

func (s *SmartDFS) search(
	currentToken, targetToken string,
	originalAmount, currentAmount float64,
	depth int,
) {
	remaining := s.config.MaxDepth - depth
	if remaining == 0 {
		return
	}

	nbrs := s.neighbors[currentToken]
	s.logf("%sSmartDFS at %s (depth=%d, amount=%.2f): %d neighbor(s)",
		indent(depth), currentToken, depth, currentAmount, len(nbrs))

	for _, n := range nbrs {
		if s.visited[n.outIdx] {
			continue
		}

		// Reachability pruning: can this neighbor reach the target in remaining-1 hops?
		if n.outIdx != s.targetIdx && remaining > 1 && s.minHops[n.outIdx][s.targetIdx] > remaining-1 {
			s.pruned++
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

		s.stack = append(s.stack, step)

		if n.outIdx == s.targetIdx {
			if len(s.completed) < s.config.TopN || out > s.threshold {
				steps := make([]route.Step, len(s.stack))
				copy(steps, s.stack)
				s.completed = append(s.completed, &route.Route{
					Steps:     steps,
					AmountIn:  originalAmount,
					AmountOut: out,
				})
				s.updateThreshold()
				s.logf("%s  -> FOUND route via %s (%s), amount_out=%.2f",
					indent(depth), n.pool.ID, n.pool.Type, out)
			}
		} else {
			s.visited[n.outIdx] = true
			s.search(n.outToken, targetToken, originalAmount, out, depth+1)
			s.visited[n.outIdx] = false
		}

		s.stack = s.stack[:len(s.stack)-1]
	}
}

func (s *SmartDFS) updateThreshold() {
	if len(s.completed) < s.config.TopN {
		return
	}
	minOut := s.completed[0].AmountOut
	for _, r := range s.completed[1:] {
		if r.AmountOut < minOut {
			minOut = r.AmountOut
		}
	}
	s.threshold = minOut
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
	algorithm.Register("smartdfs", func() algorithm.Router {
		return New(DefaultConfig())
	})
}
