package beam

import (
	"errors"
	"fmt"
	"sort"

	"github.com/slayeransh/quotes-alogorithm/pkg/algorithm"
	"github.com/slayeransh/quotes-alogorithm/pkg/graph"
	"github.com/slayeransh/quotes-alogorithm/pkg/route"
)

// Config holds beam search parameters.
type Config struct {
	BeamWidth int // number of top paths to keep at each level
	MaxHops   int // maximum number of hops in a route
}

// DefaultConfig returns a default beam search configuration.
func DefaultConfig() Config {
	return Config{
		BeamWidth: 5,
		MaxHops:   4,
	}
}

// BeamSearch implements the beam search routing algorithm.
type BeamSearch struct {
	config Config
}

// New creates a new BeamSearch router with the given config.
func New(cfg Config) *BeamSearch {
	return &BeamSearch{config: cfg}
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
	visited      map[string]bool
}

// FindBestRoute finds the best route from tokenIn to tokenOut using beam search.
//
// Algorithm:
//  1. Initialize with a single beam at the source token
//  2. At each hop, expand all beams by finding pools for the current token
//  3. Calculate amount out for each expansion, skip cycles
//  4. Collect completed routes (reached destination)
//  5. Keep only top-k candidates by amount out for next iteration
//  6. Return the best completed route
func (bs *BeamSearch) FindBestRoute(g *graph.Graph, tokenIn, tokenOut string, amountIn float64) (*route.Route, error) {
	if tokenIn == tokenOut {
		return nil, errors.New("source and destination tokens are the same")
	}

	// Initialize with a single beam at the source token.
	beams := []beam{
		{
			currentToken: tokenIn,
			amountOut:    amountIn,
			steps:        nil,
			visited:      map[string]bool{tokenIn: true},
		},
	}

	var completedRoutes []*route.Route

	for hop := 0; hop < bs.config.MaxHops; hop++ {
		var candidates []beam

		for _, b := range beams {
			pools := g.PoolsForToken(b.currentToken)

			for _, p := range pools {
				outToken, err := p.OtherToken(b.currentToken)
				if err != nil {
					continue
				}

				// Cycle prevention: skip tokens already in this path.
				if b.visited[outToken] {
					continue
				}

				out, _, err := p.AmountOut(b.currentToken, b.amountOut)
				if err != nil || out <= 0 {
					continue
				}

				step := route.Step{
					Pool:      p,
					TokenIn:   b.currentToken,
					TokenOut:  outToken,
					AmountIn:  b.amountOut,
					AmountOut: out,
				}

				// Copy steps and visited for the new beam.
				newSteps := make([]route.Step, len(b.steps)+1)
				copy(newSteps, b.steps)
				newSteps[len(b.steps)] = step

				newVisited := make(map[string]bool, len(b.visited)+1)
				for k, v := range b.visited {
					newVisited[k] = v
				}
				newVisited[outToken] = true

				if outToken == tokenOut {
					// Reached destination — collect as completed route.
					completedRoutes = append(completedRoutes, &route.Route{
						Steps:     newSteps,
						AmountIn:  amountIn,
						AmountOut: out,
					})
				} else {
					candidates = append(candidates, beam{
						currentToken: outToken,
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

		if len(candidates) > bs.config.BeamWidth {
			candidates = candidates[:bs.config.BeamWidth]
		}

		beams = candidates

		if len(beams) == 0 {
			break
		}
	}

	if len(completedRoutes) == 0 {
		return nil, fmt.Errorf("no route found from %s to %s", tokenIn, tokenOut)
	}

	// Return the best completed route.
	best := completedRoutes[0]
	for _, r := range completedRoutes[1:] {
		if r.AmountOut > best.AmountOut {
			best = r
		}
	}

	return best, nil
}

func init() {
	algorithm.Register("beam", func() algorithm.Router {
		return New(DefaultConfig())
	})
}
