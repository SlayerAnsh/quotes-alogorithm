package graph

import "github.com/slayeransh/quotes-alogorithm/pkg/pool"

// Graph represents a token graph where tokens are nodes and pools are edges.
type Graph struct {
	Adjacency map[string][]*pool.Pool
	Tokens    []string
}

// BuildGraph constructs a Graph from a slice of pools.
func BuildGraph(pools []*pool.Pool) *Graph {
	adj := make(map[string][]*pool.Pool)
	tokenSet := make(map[string]bool)

	for _, p := range pools {
		adj[p.Token1] = append(adj[p.Token1], p)
		adj[p.Token2] = append(adj[p.Token2], p)
		tokenSet[p.Token1] = true
		tokenSet[p.Token2] = true
	}

	tokens := make([]string, 0, len(tokenSet))
	for t := range tokenSet {
		tokens = append(tokens, t)
	}

	return &Graph{
		Adjacency: adj,
		Tokens:    tokens,
	}
}

// PoolsForToken returns all pools that contain the given token.
func (g *Graph) PoolsForToken(token string) []*pool.Pool {
	return g.Adjacency[token]
}

// NumTokens returns the number of unique tokens in the graph.
func (g *Graph) NumTokens() int {
	return len(g.Tokens)
}

// NumPools returns the total number of unique pools in the graph.
func (g *Graph) NumPools() int {
	seen := make(map[string]bool)
	for _, pools := range g.Adjacency {
		for _, p := range pools {
			seen[p.ID] = true
		}
	}
	return len(seen)
}
