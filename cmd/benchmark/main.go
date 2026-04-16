package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"time"

	"github.com/slayeransh/quotes-alogorithm/internal/benchmark"
	"github.com/slayeransh/quotes-alogorithm/pkg/algorithm"
	beamsearch "github.com/slayeransh/quotes-alogorithm/pkg/algorithm/beam"
	dfssearch "github.com/slayeransh/quotes-alogorithm/pkg/algorithm/dfs"
	smartdfssearch "github.com/slayeransh/quotes-alogorithm/pkg/algorithm/smartdfs"
	"github.com/slayeransh/quotes-alogorithm/pkg/dataset"
	"github.com/slayeransh/quotes-alogorithm/pkg/graph"
)

func main() {
	var (
		algo      = flag.String("algorithm", "", "Algorithm to benchmark (e.g. 'beam', 'dfs'). Empty = run all")
		numPools  = flag.Int("pools", 5000, "Number of pools to generate")
		numTokens = flag.Int("tokens", 200, "Number of unique tokens")
		beamWidth = flag.Int("beam-width", 5, "Beam width (for beam search)")
		maxHops   = flag.Int("max-hops", 4, "Maximum number of hops")
		topN      = flag.Int("top-n", 5, "Number of top routes to find (for DFS)")
		queries   = flag.Int("queries", 100, "Number of random routing queries")
		amount    = flag.Float64("amount", 1000.0, "Input amount per query")
		seed      = flag.Int64("seed", 42, "Random seed for reproducibility")
		maxCPUs   = flag.Int("max-cpus", 0, "Max CPU threads (GOMAXPROCS). 0 = use all available")
		maxMemory = flag.Int64("max-memory", 0, "Max memory in MB (soft limit via GC). 0 = unlimited")
		debugMode = flag.Bool("debug", false, "Enable detailed per-query debug logging")
	)
	flag.Parse()

	// Apply resource constraints.
	if *maxCPUs > 0 {
		prev := runtime.GOMAXPROCS(*maxCPUs)
		fmt.Fprintf(os.Stderr, "GOMAXPROCS: %d -> %d\n", prev, *maxCPUs)
	}
	if *maxMemory > 0 {
		limit := *maxMemory * 1024 * 1024
		debug.SetMemoryLimit(limit)
		fmt.Fprintf(os.Stderr, "Memory limit: %d MB\n", *maxMemory)
	}

	// Determine which algorithms to run.
	algos := determineAlgorithms(*algo)
	if len(algos) == 0 {
		fmt.Fprintln(os.Stderr, "Error: no algorithms available")
		os.Exit(1)
	}

	// Generate dataset (shared across all algorithms).
	fmt.Fprintf(os.Stderr, "Generating %d pools across %d tokens (seed=%d)...\n", *numPools, *numTokens, *seed)
	pools := dataset.Generate(dataset.Config{
		NumTokens: *numTokens,
		NumPools:  *numPools,
		Seed:      *seed,
	})
	g := graph.BuildGraph(pools)
	fmt.Fprintf(os.Stderr, "Graph: %d tokens, %d pools\n", g.NumTokens(), g.NumPools())

	// Generate queries (shared across all algorithms).
	rng := rand.New(rand.NewSource(*seed + 1))
	queryList := benchmark.GenerateQueries(g, *queries, *amount, rng)

	var allStats []*benchmark.Stats

	for _, algoName := range algos {
		fmt.Fprintf(os.Stderr, "\nRunning %d queries for %s...\n", len(queryList), algoName)

		// Set up debug logger per algorithm.
		var debugBuf bytes.Buffer
		var debugLogger *log.Logger
		if *debugMode {
			debugLogger = log.New(&debugBuf, "", 0)
		}

		router, err := getRouter(algoName, *beamWidth, *maxHops, *topN, debugLogger)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating router %s: %v\n", algoName, err)
			continue
		}

		// Build per-algorithm config.
		cfg := benchmark.RunConfig{
			Algorithm: algoName,
			Pools:     *numPools,
			Tokens:    *numTokens,
			BeamWidth: *beamWidth,
			MaxHops:   *maxHops,
			TopN:      *topN,
			Queries:   *queries,
			Amount:    *amount,
			Seed:      *seed,
			MaxCPUs:   *maxCPUs,
			MaxMemory: *maxMemory,
			Debug:     *debugMode,
		}

		// Run benchmark.
		startTime := time.Now()
		stats, details := benchmark.Run(router, g, queryList)
		totalDuration := time.Since(startTime)
		allStats = append(allStats, stats)

		// Create output directory: benchmark/<algorithm>/
		outDir := filepath.Join("benchmark", algoName)
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating output directory: %v\n", err)
			continue
		}

		// Write config.json
		writeFile(outDir, "config.json", func(w *os.File) {
			benchmark.WriteConfigJSON(w, cfg)
		})

		// Write graph.md
		writeFile(outDir, "graph.md", func(w *os.File) {
			benchmark.WriteGraphMD(w, g, pools)
		})

		// Write result.md
		writeFile(outDir, "result.md", func(w *os.File) {
			benchmark.WriteResultMD(w, []*benchmark.Stats{stats}, cfg, totalDuration)
		})

		// Write response.md
		writeFile(outDir, "response.md", func(w *os.File) {
			benchmark.WriteResponseMD(w, details, stats.AlgorithmName)
		})

		// Write debug.md (only if --debug)
		if *debugMode {
			writeFile(outDir, "debug.md", func(w *os.File) {
				benchmark.WriteDebugMD(w, debugBuf.String(), cfg)
			})
		}

		fmt.Fprintf(os.Stderr, "Results written to %s/\n", outDir)
	}

	// Print combined summary table to stdout.
	fmt.Fprintln(os.Stderr)
	benchmark.PrintTable(os.Stdout, allStats)
}

func writeFile(dir, name string, fn func(w *os.File)) {
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating %s: %v\n", path, err)
		return
	}
	defer f.Close()
	fn(f)
}

func determineAlgorithms(algo string) []string {
	if algo != "" {
		return []string{algo}
	}
	names := algorithm.List()
	sort.Strings(names)
	return names
}

func getRouter(name string, beamWidth, maxHops, topN int, logger *log.Logger) (algorithm.Router, error) {
	switch name {
	case "beam":
		return beamsearch.New(beamsearch.Config{
			BeamWidth: beamWidth,
			MaxHops:   maxHops,
			TopN:      topN,
			Logger:    logger,
		}), nil
	case "dfs":
		return dfssearch.New(dfssearch.Config{
			MaxDepth: maxHops,
			TopN:     topN,
			Logger:   logger,
		}), nil
	case "smartdfs":
		return smartdfssearch.New(smartdfssearch.Config{
			MaxDepth: maxHops,
			TopN:     topN,
			Logger:   logger,
		}), nil
	default:
		return algorithm.Get(name)
	}
}
