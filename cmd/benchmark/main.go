package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/slayeransh/quotes-alogorithm/internal/benchmark"
	"github.com/slayeransh/quotes-alogorithm/pkg/algorithm"
	beamsearch "github.com/slayeransh/quotes-alogorithm/pkg/algorithm/beam"
	"github.com/slayeransh/quotes-alogorithm/pkg/dataset"
	"github.com/slayeransh/quotes-alogorithm/pkg/graph"
)

func main() {
	var (
		algos     = flag.String("algorithm", "beam", "Comma-separated algorithm names to benchmark")
		numPools  = flag.Int("pools", 5000, "Number of pools to generate")
		numTokens = flag.Int("tokens", 200, "Number of unique tokens")
		beamWidth = flag.Int("beam-width", 5, "Beam width (for beam search)")
		maxHops   = flag.Int("max-hops", 4, "Maximum number of hops")
		queries   = flag.Int("queries", 100, "Number of random routing queries")
		amount    = flag.Float64("amount", 1000.0, "Input amount per query")
		seed      = flag.Int64("seed", 42, "Random seed for reproducibility")
		output    = flag.String("output", "table", "Output format: table or json")
		maxCPUs   = flag.Int("max-cpus", 0, "Max CPU threads (GOMAXPROCS). 0 = use all available")
		maxMemory = flag.Int64("max-memory", 0, "Max memory in MB (soft limit via GC). 0 = unlimited")
		debugMode = flag.Bool("debug", false, "Enable detailed per-query debug logging to stderr")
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

	// Set up debug logger.
	if *debugMode {
		debugLogger = log.New(os.Stderr, "[DEBUG] ", 0)
	}

	// Generate dataset.
	fmt.Fprintf(os.Stderr, "Generating %d pools across %d tokens (seed=%d)...\n", *numPools, *numTokens, *seed)
	pools := dataset.Generate(dataset.Config{
		NumTokens: *numTokens,
		NumPools:  *numPools,
		Seed:      *seed,
	})
	g := graph.BuildGraph(pools)
	fmt.Fprintf(os.Stderr, "Graph: %d tokens, %d pools\n", g.NumTokens(), g.NumPools())

	// Generate queries.
	rng := rand.New(rand.NewSource(*seed + 1))
	queryList := benchmark.GenerateQueries(g, *queries, *amount, rng)
	fmt.Fprintf(os.Stderr, "Running %d queries per algorithm...\n\n", len(queryList))

	// Run each algorithm.
	algoNames := strings.Split(*algos, ",")
	var allStats []*benchmark.Stats

	for _, name := range algoNames {
		name = strings.TrimSpace(name)
		router, err := getRouter(name, *beamWidth, *maxHops)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}

		stats := benchmark.Run(router, g, queryList)
		allStats = append(allStats, stats)
	}

	// Output results.
	switch *output {
	case "json":
		if err := benchmark.PrintJSON(os.Stdout, allStats); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing JSON: %v\n", err)
			os.Exit(1)
		}
	default:
		benchmark.PrintTable(os.Stdout, allStats)
	}
}

var debugLogger *log.Logger

func getRouter(name string, beamWidth, maxHops int) (algorithm.Router, error) {
	if name == "beam" {
		return beamsearch.New(beamsearch.Config{
			BeamWidth: beamWidth,
			MaxHops:   maxHops,
			Logger:    debugLogger,
		}), nil
	}
	return algorithm.Get(name)
}
