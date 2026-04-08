package dataset

import (
	"fmt"
	"math/rand"

	"github.com/slayeransh/quotes-alogorithm/pkg/pool"
)

// Config controls synthetic dataset generation.
type Config struct {
	NumTokens int
	NumPools  int
	Seed      int64
}

// DefaultConfig returns default generation parameters.
func DefaultConfig() Config {
	return Config{
		NumTokens: 200,
		NumPools:  5000,
		Seed:      42,
	}
}

const numMajorTokens = 5

// Generate creates a synthetic set of DEX pools.
//
// Strategy:
//   - First 5 tokens are "major" hub tokens (high connectivity, deep liquidity)
//   - Hub-spoke phase: each major token gets pools with random minor tokens
//   - Random pairs phase: remaining pools are random token pairs
//   - Major-to-major pools are StableSwap; others are ConstantProduct
func Generate(cfg Config) []*pool.Pool {
	rng := rand.New(rand.NewSource(cfg.Seed))

	tokens := make([]string, cfg.NumTokens)
	for i := range tokens {
		tokens[i] = fmt.Sprintf("TOKEN_%d", i)
	}

	// Track existing pairs to avoid duplicates.
	type pair struct{ a, b string }
	existing := make(map[pair]bool)
	makePairKey := func(t1, t2 string) pair {
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		return pair{t1, t2}
	}

	var pools []*pool.Pool
	poolID := 0

	addPool := func(t1, t2 string) bool {
		key := makePairKey(t1, t2)
		if existing[key] || t1 == t2 {
			return false
		}
		existing[key] = true

		isMajor1 := tokenIndex(t1) < numMajorTokens
		isMajor2 := tokenIndex(t2) < numMajorTokens

		var ptype pool.PoolType
		if isMajor1 && isMajor2 {
			ptype = pool.StableSwap
		} else {
			ptype = pool.ConstantProduct
		}

		var r1, r2 float64
		if isMajor1 || isMajor2 {
			// Deep liquidity for major token pools.
			r1 = 100_000 + rng.Float64()*9_900_000
			r2 = 100_000 + rng.Float64()*9_900_000
		} else {
			// Thinner liquidity for minor-minor pools.
			r1 = 1_000 + rng.Float64()*499_000
			r2 = 1_000 + rng.Float64()*499_000
		}

		pools = append(pools, &pool.Pool{
			ID:       fmt.Sprintf("pool_%d", poolID),
			Token1:   t1,
			Token2:   t2,
			Reserve1: r1,
			Reserve2: r2,
			Type:     ptype,
		})
		poolID++
		return true
	}

	// Hub-spoke phase: connect major tokens to random minor tokens.
	for i := 0; i < numMajorTokens; i++ {
		major := tokens[i]
		// Each major token gets 20-50 connections.
		numConnections := 20 + rng.Intn(31)
		for j := 0; j < numConnections && poolID < cfg.NumPools; j++ {
			minor := tokens[numMajorTokens+rng.Intn(cfg.NumTokens-numMajorTokens)]
			addPool(major, minor)
		}
	}

	// Major-major pairs.
	for i := 0; i < numMajorTokens; i++ {
		for j := i + 1; j < numMajorTokens && poolID < cfg.NumPools; j++ {
			addPool(tokens[i], tokens[j])
		}
	}

	// Random pairs phase: fill remaining pools.
	attempts := 0
	for poolID < cfg.NumPools && attempts < cfg.NumPools*10 {
		t1 := tokens[rng.Intn(cfg.NumTokens)]
		t2 := tokens[rng.Intn(cfg.NumTokens)]
		addPool(t1, t2)
		attempts++
	}

	return pools
}

// tokenIndex extracts the numeric index from a token name like "TOKEN_42".
func tokenIndex(token string) int {
	var idx int
	fmt.Sscanf(token, "TOKEN_%d", &idx)
	return idx
}
