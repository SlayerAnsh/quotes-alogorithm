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
pkg/algorithm/dfs/   DFS max-hop implementation (top N routes)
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

### DFS Max-Hop

A depth-first search that exhaustively explores all paths up to depth `d` and returns the top `n` routes by output amount. Unlike beam search which prunes aggressively, DFS guarantees finding the optimal route within the depth limit at the cost of higher computation.

**How it works:**
1. Start at the source token with the input amount
2. Recursively explore all pools for the current token
3. Skip visited tokens to prevent cycles
4. When the destination is reached, record the route
5. Backtrack and continue exploring (standard DFS with backtracking)
6. Return the top N routes sorted by output amount

**Parameters:**
- `top-n` (default: 5) — number of top routes to return
- `max-hops` (default: 4) — maximum route depth

## Pool Types

| Type | Formula |
|------|---------|
| Constant Product | `out = (reserveOut * amountIn) / (reserveIn + amountIn)` |
| Stable Swap | Same as above with a 0.1% tighter spread factor |

## Usage

```bash
# Beam search benchmark
go run ./cmd/benchmark --algorithm=beam --pools=1000 --tokens=100 --queries=50 --beam-width=10

# DFS benchmark (find top 3 routes, max depth 5)
go run ./cmd/benchmark --algorithm=dfs --pools=1000 --tokens=100 --queries=50 --top-n=3 --max-hops=5

# With debug logging
go run ./cmd/benchmark --algorithm=dfs --pools=30 --tokens=10 --queries=5 --debug
```

### CLI Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--algorithm` | *(required)* | Algorithm to benchmark (`beam`, `dfs`) |
| `--pools` | `5000` | Number of pools to generate |
| `--tokens` | `200` | Number of unique tokens |
| `--beam-width` | `5` | Beam width (beam search) |
| `--max-hops` | `4` | Maximum hops / depth per route |
| `--top-n` | `5` | Number of top routes to find (DFS) |
| `--queries` | `100` | Number of random routing queries |
| `--amount` | `1000.0` | Input amount per query |
| `--seed` | `42` | RNG seed for reproducibility |
| `--max-cpus` | `0` | Max CPU threads (0 = all available) |
| `--max-memory` | `0` | Max memory in MB (0 = unlimited) |
| `--debug` | `false` | Enable detailed per-query debug logging |

### Example Output

```
Algorithm       | Queries   | Found   | Avg Time     | P50          | P99          | Avg Hops   | Avg Output     | Peak Mem   | Alloc      | GCs
----------------+-----------+---------+--------------+--------------+--------------+------------+----------------+------------+------------+------
beam(k=5)       | 100       | 100/100 | 1.1ms        | 951us        | 2.8ms        | 3.7        | 1014281.93     | 10.2MB     | 12.5MB     | 3
dfs(n=5,d=4)    | 100       | 100/100 | 30.8ms       | 29.1ms       | 71.3ms       | 4.0        | 1062048.07     | 11.0MB     | 1902.9MB   | 679
```

Results are written to `benchmark/<algorithm>/` with `config.json`, `graph.md`, `result.md`, and `debug.md` (when `--debug` is enabled).

## Adding a New Algorithm

1. Create `pkg/algorithm/<name>/<name>.go` implementing the `algorithm.Router` interface
2. Register via `init()`: `algorithm.Register("<name>", func() algorithm.Router { ... })`
3. Add a blank import in `cmd/benchmark/main.go`
4. Run with `--algorithm=<name>`

## CI

A GitHub Actions workflow runs the benchmark on every PR to `main` and posts results as a comment.
