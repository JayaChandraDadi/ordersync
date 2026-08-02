package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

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

type comparisonReport struct {
	GeneratedAt string `json:"generated_at"`

	Baseline  benchmarkReport `json:"baseline"`
	Optimized benchmarkReport `json:"optimized"`

	ThroughputImprovementPercent float64 `json:"throughput_improvement_percent"`
	AverageLatencyReduction      float64 `json:"average_latency_reduction_percent"`
	P95LatencyReduction          float64 `json:"p95_latency_reduction_percent"`
	ElapsedTimeReduction         float64 `json:"elapsed_time_reduction_percent"`

	CorrectnessMatched bool `json:"correctness_matched"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(
			os.Stderr,
			"benchmark comparison failed: %v\n",
			err,
		)

		os.Exit(1)
	}
}

func run() error {
	baselinePath := flag.String(
		"baseline",
		"benchmarks/results/baseline.json",
		"path to baseline benchmark JSON",
	)

	optimizedPath := flag.String(
		"optimized",
		"benchmarks/results/optimized.json",
		"path to optimized benchmark JSON",
	)

	jsonOutputPath := flag.String(
		"json",
		"benchmarks/results/comparison.json",
		"path for comparison JSON",
	)

	markdownOutputPath := flag.String(
		"markdown",
		"benchmarks/results/comparison.md",
		"path for comparison Markdown",
	)

	flag.Parse()

	baseline, err := readBenchmarkReport(
		*baselinePath,
	)
	if err != nil {
		return fmt.Errorf(
			"read baseline report: %w",
			err,
		)
	}

	optimized, err := readBenchmarkReport(
		*optimizedPath,
	)
	if err != nil {
		return fmt.Errorf(
			"read optimized report: %w",
			err,
		)
	}

	if err := validateComparableWorkloads(
		baseline,
		optimized,
	); err != nil {
		return err
	}

	comparison := comparisonReport{
		GeneratedAt: time.Now().
			UTC().
			Format(time.RFC3339),

		Baseline:  baseline,
		Optimized: optimized,

		ThroughputImprovementPercent: percentIncrease(
			baseline.ThroughputPerSecond,
			optimized.ThroughputPerSecond,
		),

		AverageLatencyReduction: percentReduction(
			baseline.AverageLatencyMillis,
			optimized.AverageLatencyMillis,
		),

		P95LatencyReduction: percentReduction(
			baseline.P95LatencyMillis,
			optimized.P95LatencyMillis,
		),

		ElapsedTimeReduction: percentReduction(
			baseline.ElapsedSeconds,
			optimized.ElapsedSeconds,
		),

		CorrectnessMatched: correctnessMatches(
			baseline,
			optimized,
		),
	}

	printComparison(comparison)

	if err := writeJSONReport(
		*jsonOutputPath,
		comparison,
	); err != nil {
		return err
	}

	if err := writeMarkdownReport(
		*markdownOutputPath,
		comparison,
	); err != nil {
		return err
	}

	fmt.Println()
	fmt.Printf(
		"JSON comparison written to %s\n",
		*jsonOutputPath,
	)

	fmt.Printf(
		"Markdown comparison written to %s\n",
		*markdownOutputPath,
	)

	if !comparison.CorrectnessMatched {
		return fmt.Errorf(
			"baseline and optimized correctness results do not match",
		)
	}

	return nil
}

func readBenchmarkReport(
	path string,
) (benchmarkReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return benchmarkReport{}, fmt.Errorf(
			"read %s: %w",
			path,
			err,
		)
	}

	var report benchmarkReport

	if err := json.Unmarshal(
		data,
		&report,
	); err != nil {
		return benchmarkReport{}, fmt.Errorf(
			"decode %s: %w",
			path,
			err,
		)
	}

	return report, nil
}

func validateComparableWorkloads(
	baseline benchmarkReport,
	optimized benchmarkReport,
) error {
	switch {
	case baseline.OrderCount != optimized.OrderCount:
		return fmt.Errorf(
			"order counts differ: baseline=%d optimized=%d",
			baseline.OrderCount,
			optimized.OrderCount,
		)

	case baseline.ContendersPerOrder !=
		optimized.ContendersPerOrder:
		return fmt.Errorf(
			"contender counts differ: baseline=%d optimized=%d",
			baseline.ContendersPerOrder,
			optimized.ContendersPerOrder,
		)

	case baseline.WorkerCount != optimized.WorkerCount:
		return fmt.Errorf(
			"worker counts differ: baseline=%d optimized=%d",
			baseline.WorkerCount,
			optimized.WorkerCount,
		)

	case baseline.TotalAttempts != optimized.TotalAttempts:
		return fmt.Errorf(
			"total attempts differ: baseline=%d optimized=%d",
			baseline.TotalAttempts,
			optimized.TotalAttempts,
		)
	}

	return nil
}

func correctnessMatches(
	baseline benchmarkReport,
	optimized benchmarkReport,
) bool {
	return baseline.UnexpectedErrors == 0 &&
		optimized.UnexpectedErrors == 0 &&
		baseline.SuccessfulAttempts ==
			optimized.SuccessfulAttempts &&
		baseline.VersionConflicts ==
			optimized.VersionConflicts &&
		baseline.AllocatedOrders ==
			optimized.AllocatedOrders &&
		baseline.HistoryEvents ==
			optimized.HistoryEvents
}

func percentIncrease(
	original float64,
	newValue float64,
) float64 {
	if original == 0 {
		return 0
	}

	return ((newValue - original) / original) * 100
}

func percentReduction(
	original float64,
	newValue float64,
) float64 {
	if original == 0 {
		return 0
	}

	return ((original - newValue) / original) * 100
}

func printComparison(
	comparison comparisonReport,
) {
	fmt.Println()
	fmt.Println("OrderSync benchmark comparison")
	fmt.Println("------------------------------")

	fmt.Printf(
		"Workload: %d orders × %d contenders = %d attempts\n",
		comparison.Baseline.OrderCount,
		comparison.Baseline.ContendersPerOrder,
		comparison.Baseline.TotalAttempts,
	)

	fmt.Printf(
		"Workers: %d\n",
		comparison.Baseline.WorkerCount,
	)

	fmt.Println()

	fmt.Printf(
		"%-24s %-14s %-14s\n",
		"Metric",
		"Baseline",
		"Optimized",
	)

	fmt.Printf(
		"%-24s %-14.2f %-14.2f\n",
		"Throughput/sec",
		comparison.Baseline.ThroughputPerSecond,
		comparison.Optimized.ThroughputPerSecond,
	)

	fmt.Printf(
		"%-24s %-14.3f %-14.3f\n",
		"Average latency ms",
		comparison.Baseline.AverageLatencyMillis,
		comparison.Optimized.AverageLatencyMillis,
	)

	fmt.Printf(
		"%-24s %-14.3f %-14.3f\n",
		"p95 latency ms",
		comparison.Baseline.P95LatencyMillis,
		comparison.Optimized.P95LatencyMillis,
	)

	fmt.Printf(
		"%-24s %-14.3f %-14.3f\n",
		"Elapsed seconds",
		comparison.Baseline.ElapsedSeconds,
		comparison.Optimized.ElapsedSeconds,
	)

	fmt.Println()

	fmt.Printf(
		"Throughput improvement: %.2f%%\n",
		comparison.ThroughputImprovementPercent,
	)

	fmt.Printf(
		"Average latency reduction: %.2f%%\n",
		comparison.AverageLatencyReduction,
	)

	fmt.Printf(
		"p95 latency reduction: %.2f%%\n",
		comparison.P95LatencyReduction,
	)

	fmt.Printf(
		"Elapsed-time reduction: %.2f%%\n",
		comparison.ElapsedTimeReduction,
	)

	fmt.Printf(
		"Correctness matched: %t\n",
		comparison.CorrectnessMatched,
	)
}

func writeJSONReport(
	path string,
	report comparisonReport,
) error {
	if err := createParentDirectory(path); err != nil {
		return err
	}

	data, err := json.MarshalIndent(
		report,
		"",
		"  ",
	)
	if err != nil {
		return fmt.Errorf(
			"encode comparison JSON: %w",
			err,
		)
	}

	data = append(data, '\n')

	if err := os.WriteFile(
		path,
		data,
		0o644,
	); err != nil {
		return fmt.Errorf(
			"write comparison JSON: %w",
			err,
		)
	}

	return nil
}

func writeMarkdownReport(
	path string,
	comparison comparisonReport,
) error {
	if err := createParentDirectory(path); err != nil {
		return err
	}

	content := fmt.Sprintf(
		`# OrderSync Benchmark Comparison

## Workload

- Orders: %d
- Contenders per order: %d
- Workers: %d
- Total attempts: %d

## Results

| Metric | Baseline row lock | Optimized conditional update |
|---|---:|---:|
| Throughput | %.2f attempts/sec | %.2f attempts/sec |
| Average latency | %.3f ms | %.3f ms |
| p95 latency | %.3f ms | %.3f ms |
| Elapsed time | %.3f sec | %.3f sec |
| Successful transitions | %d | %d |
| Version conflicts | %d | %d |
| Unexpected errors | %d | %d |
| Allocated orders | %d | %d |
| Audit events | %d | %d |

## Improvement

- Throughput improvement: **%.2f%%**
- Average latency reduction: **%.2f%%**
- p95 latency reduction: **%.2f%%**
- Elapsed-time reduction: **%.2f%%**
- Correctness matched: **%t**

The optimized implementation performs validation before the critical database operation and uses a conditional update based on the expected status and version. Stale requests fail without first performing a separate row-locking query.
`,
		comparison.Baseline.OrderCount,
		comparison.Baseline.ContendersPerOrder,
		comparison.Baseline.WorkerCount,
		comparison.Baseline.TotalAttempts,

		comparison.Baseline.ThroughputPerSecond,
		comparison.Optimized.ThroughputPerSecond,

		comparison.Baseline.AverageLatencyMillis,
		comparison.Optimized.AverageLatencyMillis,

		comparison.Baseline.P95LatencyMillis,
		comparison.Optimized.P95LatencyMillis,

		comparison.Baseline.ElapsedSeconds,
		comparison.Optimized.ElapsedSeconds,

		comparison.Baseline.SuccessfulAttempts,
		comparison.Optimized.SuccessfulAttempts,

		comparison.Baseline.VersionConflicts,
		comparison.Optimized.VersionConflicts,

		comparison.Baseline.UnexpectedErrors,
		comparison.Optimized.UnexpectedErrors,

		comparison.Baseline.AllocatedOrders,
		comparison.Optimized.AllocatedOrders,

		comparison.Baseline.HistoryEvents,
		comparison.Optimized.HistoryEvents,

		comparison.ThroughputImprovementPercent,
		comparison.AverageLatencyReduction,
		comparison.P95LatencyReduction,
		comparison.ElapsedTimeReduction,
		comparison.CorrectnessMatched,
	)

	if err := os.WriteFile(
		path,
		[]byte(content),
		0o644,
	); err != nil {
		return fmt.Errorf(
			"write comparison Markdown: %w",
			err,
		)
	}

	return nil
}

func createParentDirectory(
	path string,
) error {
	directory := filepath.Dir(path)

	if err := os.MkdirAll(
		directory,
		0o755,
	); err != nil {
		return fmt.Errorf(
			"create directory %s: %w",
			directory,
			err,
		)
	}

	return nil
}
