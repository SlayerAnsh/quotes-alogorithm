# quotes-alogorithm

Routing algorithm benchmarks for decentralized exchanges (DEX). Finds optimal token swap routes across thousands of liquidity pools.

## Project Structure

```
cmd/benchmark/       CLI to benchmark routing algorithms
pkg/pool/            Pool type, constant product & stable swap math
pkg/graph/           Token adjacency graph built from pools
pkg/route/           Route and Step types for multi-hop swap paths
pkg/algorithm/       Router interface and algorithm registry
pkg/algorithm/beam/  Beam search implementation
pkg/dataset/         Synthetic pool data generator
internal/benchmark/  Benchmark runner and reporting
```

## Algorithms

### Beam Search

A heuristic graph search that keeps only the top-k (beam width) most promising partial paths at each hop level. This makes it memory-efficient for large pool graphs while finding near-optimal routes.

**How it works:**
1. Start at the source token with the input amount
2. At each hop, expand all current beams through available pools
3. Calculate output amounts, skip cycles (visited tokens)
4. Keep only the top-k candidates by output amount
5. Collect completed routes that reach the destination
6. Return the best route found

**Parameters:**
- `beam-width` (default: 5) — number of top paths retained per level
- `max-hops` (default: 4) — maximum route length

## Pool Types

| Type | Formula |
|------|---------|
| Constant Product | `out = (reserveOut * amountIn) / (reserveIn + amountIn)` |
| Stable Swap | Same as above with a 0.1% tighter spread factor |

## Usage

```bash
# Default benchmark (5000 pools, 200 tokens, 100 queries)
go run ./cmd/benchmark

# Custom parameters
go run ./cmd/benchmark --pools=1000 --tokens=100 --queries=50 --beam-width=10

# JSON output
go run ./cmd/benchmark --output=json
```

### CLI Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--algorithm` | `beam` | Comma-separated algorithm names |
| `--pools` | `5000` | Number of pools to generate |
| `--tokens` | `200` | Number of unique tokens |
| `--beam-width` | `5` | Beam width for beam search |
| `--max-hops` | `4` | Maximum hops per route |
| `--queries` | `100` | Number of random routing queries |
| `--amount` | `1000.0` | Input amount per query |
| `--seed` | `42` | RNG seed for reproducibility |
| `--output` | `table` | Output format: `table` or `json` |

### Example Output

```
Algorithm       | Queries   | Found   | Avg Time     | P50          | P99          | Avg Hops   | Avg Output
----------------+-----------+---------+--------------+--------------+--------------+------------+-----------
beam(k=5)       | 100       | 100/100 | 1.1ms        | 951us        | 2.8ms        | 3.7        | 1014281.93
```

## Adding a New Algorithm

1. Create `pkg/algorithm/<name>/<name>.go` implementing the `algorithm.Router` interface
2. Register via `init()`: `algorithm.Register("<name>", func() algorithm.Router { ... })`
3. Add a blank import in `cmd/benchmark/main.go`
4. Run with `--algorithm=<name>`

## CI

A GitHub Actions workflow runs the benchmark on every PR to `main` and posts results as a comment.
