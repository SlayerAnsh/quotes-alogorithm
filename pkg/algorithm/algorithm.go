package algorithm

import (
	"fmt"

	"github.com/slayeransh/quotes-alogorithm/pkg/graph"
	"github.com/slayeransh/quotes-alogorithm/pkg/route"
)

// Router is the interface every routing algorithm must implement.
type Router interface {
	// Name returns the algorithm name for display in benchmark reports.
	Name() string

	// FindBestRoute finds the best route from tokenIn to tokenOut for amountIn.
	FindBestRoute(g *graph.Graph, tokenIn, tokenOut string, amountIn float64) (*route.Route, error)
}

// Preparer is an optional interface a Router can implement to pre-compute
// graph structures before the benchmark query loop. The runner calls
// Prepare once before executing queries, allowing the algorithm to build
// caches (neighbor expansion tables, token indices, etc.) that are reused
// across all queries.
type Preparer interface {
	Prepare(g *graph.Graph)
}

// MultiRouter is an optional interface for algorithms that can return
// multiple routes per query (e.g. DFS top-N). The runner uses this to
// capture all routes for the response report.
type MultiRouter interface {
	FindTopRoutes(g *graph.Graph, tokenIn, tokenOut string, amountIn float64) []*route.Route
}

var registry = map[string]func() Router{}

// Register adds an algorithm factory to the registry.
func Register(name string, factory func() Router) {
	registry[name] = factory
}

// Get returns a new Router instance by name.
func Get(name string) (Router, error) {
	factory, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("algorithm %q not registered", name)
	}
	return factory(), nil
}

// List returns all registered algorithm names.
func List() []string {
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	return names
}
