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
