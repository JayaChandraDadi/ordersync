package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/JayaChandraDadi/ordersync/internal/order"
	"github.com/JayaChandraDadi/ordersync/internal/platform/database"
)

const defaultBenchmarkDatabaseURL = "postgres://ordersync:ordersync@localhost:5433/ordersync_bench?sslmode=disable"

type transitionFunction func(
	ctx context.Context,
	params order.TransitionOrderParams,
) (*order.Order, error)

type attemptResult struct {
	duration time.Duration
	err      error
}

type benchmarkReport struct {
	Timestamp            string  `json:"timestamp"`
	Mode                 string  `json:"mode"`
	OrderCount           int     `json:"order_count"`
	ContendersPerOrder   int     `json:"contenders_per_order"`
	WorkerCount          int     `json:"worker_count"`
	TotalAttempts        int     `json:"total_attempts"`
	SuccessfulAttempts   int     `json:"successful_attempts"`
	VersionConflicts     int     `json:"version_conflicts"`
	UnexpectedErrors     int     `json:"unexpected_errors"`
	ElapsedSeconds       float64 `json:"elapsed_seconds"`
	ThroughputPerSecond  float64 `json:"throughput_per_second"`
	AverageLatencyMillis float64 `json:"average_latency_ms"`
	P95LatencyMillis     float64 `json:"p95_latency_ms"`
	AllocatedOrders      int     `json:"allocated_orders"`
	HistoryEvents        int     `json:"history_events"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(
			os.Stderr,
			"benchmark failed: %v\n",
			err,
		)

		os.Exit(1)
	}
}

func run() error {
	mode := flag.String(
		"mode",
		"baseline",
		"transition mode: baseline or optimized",
	)

	orderCount := flag.Int(
		"orders",
		200,
		"number of independent orders",
	)

	contendersPerOrder := flag.Int(
		"contenders",
		10,
		"concurrent transition attempts per order",
	)

	workerCount := flag.Int(
		"workers",
		50,
		"number of concurrent workers",
	)

	outputPath := flag.String(
		"output",
		"",
		"optional JSON report output path",
	)

	flag.Parse()

	if *orderCount <= 0 {
		return fmt.Errorf(
			"orders must be greater than zero",
		)
	}

	if *contendersPerOrder <= 0 {
		return fmt.Errorf(
			"contenders must be greater than zero",
		)
	}

	if *workerCount <= 0 {
		return fmt.Errorf(
			"workers must be greater than zero",
		)
	}

	databaseURL := os.Getenv(
		"BENCH_DATABASE_URL",
	)

	if databaseURL == "" {
		databaseURL = defaultBenchmarkDatabaseURL
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Minute,
	)

	defer cancel()

	pool, err := database.NewPool(
		ctx,
		databaseURL,
	)

	if err != nil {
		return fmt.Errorf(
			"connect to benchmark database: %w",
			err,
		)
	}

	defer pool.Close()

	repository := order.NewPostgresRepository(
		pool,
	)

	var transition transitionFunction

	switch *mode {
	case "baseline":
		transition =
			repository.TransitionWithRowLock

	case "optimized":
		transition =
			repository.Transition

	default:
		return fmt.Errorf(
			"unsupported mode %q",
			*mode,
		)
	}

	fmt.Printf(
		"Preparing %d benchmark orders...\n",
		*orderCount,
	)

	orderIDs := make(
		[]string,
		0,
		*orderCount,
	)

	for index := 0; index < *orderCount; index++ {
		created, err := repository.Create(
			ctx,
			order.CreateOrderParams{
				ExternalOrderID: fmt.Sprintf(
					"BENCH-%s-%06d",
					*mode,
					index,
				),
				RetailerID: "benchmark-retailer",
				ActorID:    "benchmark-setup",
				Items: []order.OrderItem{
					{
						SKU: fmt.Sprintf(
							"SKU-%06d",
							index,
						),
						ProductName: "Benchmark Product",
						Quantity:    1,
						UnitPrice:   1000,
					},
				},
			},
		)

		if err != nil {
			return fmt.Errorf(
				"create benchmark order %d: %w",
				index,
				err,
			)
		}

		orderIDs = append(
			orderIDs,
			created.ID,
		)
	}

	totalAttempts :=
		*orderCount * *contendersPerOrder

	tasks := make(
		[]order.TransitionOrderParams,
		0,
		totalAttempts,
	)

	for _, orderID := range orderIDs {
		for contender := 0; contender < *contendersPerOrder; contender++ {
			tasks = append(
				tasks,
				order.TransitionOrderParams{
					OrderID:         orderID,
					ExpectedVersion: 1,

					FromStatus: order.StatusPlaced,
					ToStatus:   order.StatusAllocated,

					SupplierID: fmt.Sprintf(
						"supplier-%02d",
						contender,
					),

					ActorID: "benchmark-worker",
					Reason:  "concurrent allocation benchmark",
				},
			)
		}
	}

	// Fixed seed makes task ordering reproducible.
	randomGenerator := rand.New(
		rand.NewSource(42),
	)

	randomGenerator.Shuffle(
		len(tasks),
		func(first int, second int) {
			tasks[first], tasks[second] =
				tasks[second], tasks[first]
		},
	)

	jobs := make(
		chan order.TransitionOrderParams,
		len(tasks),
	)

	results := make(
		chan attemptResult,
		len(tasks),
	)

	startGate := make(chan struct{})

	for _, task := range tasks {
		jobs <- task
	}

	close(jobs)

	var waitGroup sync.WaitGroup

	waitGroup.Add(*workerCount)

	for worker := 0; worker < *workerCount; worker++ {
		go func() {
			defer waitGroup.Done()

			<-startGate

			for task := range jobs {
				startedAt := time.Now()

				_, transitionError :=
					transition(
						ctx,
						task,
					)

				results <- attemptResult{
					duration: time.Since(
						startedAt,
					),
					err: transitionError,
				}
			}
		}()
	}

	fmt.Printf(
		"Running %d attempts with %d workers...\n",
		totalAttempts,
		*workerCount,
	)

	benchmarkStartedAt := time.Now()

	close(startGate)

	waitGroup.Wait()

	elapsed := time.Since(
		benchmarkStartedAt,
	)

	close(results)

	durations := make(
		[]time.Duration,
		0,
		totalAttempts,
	)

	successCount := 0
	conflictCount := 0
	unexpectedErrorCount := 0

	var totalLatency time.Duration

	for result := range results {
		durations = append(
			durations,
			result.duration,
		)

		totalLatency += result.duration

		switch {
		case result.err == nil:
			successCount++

		case errors.Is(
			result.err,
			order.ErrOrderVersionConflict,
		):
			conflictCount++

		default:
			unexpectedErrorCount++

			fmt.Fprintf(
				os.Stderr,
				"unexpected transition error: %v\n",
				result.err,
			)
		}
	}

	sort.Slice(
		durations,
		func(first int, second int) bool {
			return durations[first] <
				durations[second]
		},
	)

	averageLatency :=
		totalLatency / time.Duration(
			len(durations),
		)

	p95Index := int(
		math.Ceil(
			0.95*float64(
				len(durations),
			),
		),
	) - 1

	if p95Index < 0 {
		p95Index = 0
	}

	p95Latency := durations[p95Index]

	throughput :=
		float64(totalAttempts) /
			elapsed.Seconds()

	var allocatedOrders int

	err = pool.QueryRow(
		ctx,
		`
			SELECT COUNT(*)
			FROM orders
			WHERE status = 'ALLOCATED'
			  AND version = 2
		`,
	).Scan(&allocatedOrders)

	if err != nil {
		return fmt.Errorf(
			"count allocated benchmark orders: %w",
			err,
		)
	}

	var historyEvents int

	err = pool.QueryRow(
		ctx,
		`
			SELECT COUNT(*)
			FROM order_status_history
		`,
	).Scan(&historyEvents)

	if err != nil {
		return fmt.Errorf(
			"count benchmark history events: %w",
			err,
		)
	}

	report := benchmarkReport{
		Timestamp: time.Now().
			UTC().
			Format(time.RFC3339),

		Mode:               *mode,
		OrderCount:         *orderCount,
		ContendersPerOrder: *contendersPerOrder,
		WorkerCount:        *workerCount,
		TotalAttempts:      totalAttempts,
		SuccessfulAttempts: successCount,
		VersionConflicts:   conflictCount,
		UnexpectedErrors:   unexpectedErrorCount,

		ElapsedSeconds: elapsed.Seconds(),

		ThroughputPerSecond: throughput,

		AverageLatencyMillis: float64(
			averageLatency.Microseconds(),
		) / 1000,

		P95LatencyMillis: float64(
			p95Latency.Microseconds(),
		) / 1000,

		AllocatedOrders: allocatedOrders,
		HistoryEvents:   historyEvents,
	}

	printReport(report)

	if *outputPath != "" {
		if err := writeReport(
			*outputPath,
			report,
		); err != nil {
			return err
		}

		fmt.Printf(
			"Report written to %s\n",
			*outputPath,
		)
	}

	if unexpectedErrorCount != 0 {
		return fmt.Errorf(
			"benchmark encountered %d unexpected errors",
			unexpectedErrorCount,
		)
	}

	if successCount != *orderCount {
		return fmt.Errorf(
			"successful transitions = %d, want %d",
			successCount,
			*orderCount,
		)
	}

	expectedConflicts :=
		totalAttempts - *orderCount

	if conflictCount != expectedConflicts {
		return fmt.Errorf(
			"version conflicts = %d, want %d",
			conflictCount,
			expectedConflicts,
		)
	}

	if allocatedOrders != *orderCount {
		return fmt.Errorf(
			"allocated orders = %d, want %d",
			allocatedOrders,
			*orderCount,
		)
	}

	expectedHistoryEvents :=
		*orderCount * 2

	if historyEvents != expectedHistoryEvents {
		return fmt.Errorf(
			"history events = %d, want %d",
			historyEvents,
			expectedHistoryEvents,
		)
	}

	return nil
}

func printReport(
	report benchmarkReport,
) {
	fmt.Println()
	fmt.Println("OrderSync benchmark result")
	fmt.Println("--------------------------")

	fmt.Printf(
		"Mode:                  %s\n",
		report.Mode,
	)

	fmt.Printf(
		"Orders:                %d\n",
		report.OrderCount,
	)

	fmt.Printf(
		"Contenders per order:  %d\n",
		report.ContendersPerOrder,
	)

	fmt.Printf(
		"Workers:               %d\n",
		report.WorkerCount,
	)

	fmt.Printf(
		"Total attempts:        %d\n",
		report.TotalAttempts,
	)

	fmt.Printf(
		"Successful attempts:   %d\n",
		report.SuccessfulAttempts,
	)

	fmt.Printf(
		"Version conflicts:     %d\n",
		report.VersionConflicts,
	)

	fmt.Printf(
		"Unexpected errors:     %d\n",
		report.UnexpectedErrors,
	)

	fmt.Printf(
		"Elapsed:               %.3f seconds\n",
		report.ElapsedSeconds,
	)

	fmt.Printf(
		"Throughput:            %.2f attempts/second\n",
		report.ThroughputPerSecond,
	)

	fmt.Printf(
		"Average latency:       %.3f ms\n",
		report.AverageLatencyMillis,
	)

	fmt.Printf(
		"p95 latency:           %.3f ms\n",
		report.P95LatencyMillis,
	)

	fmt.Printf(
		"Allocated orders:      %d\n",
		report.AllocatedOrders,
	)

	fmt.Printf(
		"History events:        %d\n",
		report.HistoryEvents,
	)
}

func writeReport(
	outputPath string,
	report benchmarkReport,
) error {
	directory := filepath.Dir(
		outputPath,
	)

	if err := os.MkdirAll(
		directory,
		0o755,
	); err != nil {
		return fmt.Errorf(
			"create report directory: %w",
			err,
		)
	}

	encodedReport, err := json.MarshalIndent(
		report,
		"",
		"  ",
	)

	if err != nil {
		return fmt.Errorf(
			"encode benchmark report: %w",
			err,
		)
	}

	encodedReport = append(
		encodedReport,
		'\n',
	)

	if err := os.WriteFile(
		outputPath,
		encodedReport,
		0o644,
	); err != nil {
		return fmt.Errorf(
			"write benchmark report: %w",
			err,
		)
	}

	return nil
}
