package route

import "github.com/slayeransh/quotes-alogorithm/pkg/pool"

// Step represents a single hop through a liquidity pool.
type Step struct {
	Pool      *pool.Pool
	TokenIn   string
	TokenOut  string
	AmountIn  float64
	AmountOut float64
}

// Route represents a complete path from a source token to a destination token.
type Route struct {
	Steps     []Step
	AmountIn  float64
	AmountOut float64
}

// Hops returns the number of hops in the route.
func (r *Route) Hops() int {
	return len(r.Steps)
}

// TokenPath returns the sequence of tokens in the route.
func (r *Route) TokenPath() []string {
	if len(r.Steps) == 0 {
		return nil
	}
	path := make([]string, 0, len(r.Steps)+1)
	path = append(path, r.Steps[0].TokenIn)
	for _, s := range r.Steps {
		path = append(path, s.TokenOut)
	}
	return path
}
