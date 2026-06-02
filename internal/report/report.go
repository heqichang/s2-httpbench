package report

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/httpbench/httpbench/internal/stats"
)

type JSONReport struct {
	StartTime    time.Time       `json:"start_time"`
	EndTime      time.Time       `json:"end_time"`
	TotalTimeMs  int64           `json:"total_time_ms"`
	TotalRequests int64          `json:"total_requests"`
	SuccessCount int64           `json:"success_count"`
	ErrorCount   int64           `json:"error_count"`
	SuccessRate  float64         `json:"success_rate_percent"`
	AverageQPS   float64         `json:"average_qps"`
	PeakQPS      float64         `json:"peak_qps"`
	Latency      LatencyReport   `json:"latency"`
	ResponseSize ResponseReport  `json:"response_size"`
	Errors       map[string]int64 `json:"errors"`
	StatusCodes  map[string]int64 `json:"status_codes"`
}

type LatencyReport struct {
	MinMs   float64 `json:"min_ms"`
	MaxMs   float64 `json:"max_ms"`
	MeanMs  float64 `json:"mean_ms"`
	P50Ms   float64 `json:"p50_ms"`
	P90Ms   float64 `json:"p90_ms"`
	P95Ms   float64 `json:"p95_ms"`
	P99Ms   float64 `json:"p99_ms"`
}

type ResponseReport struct {
	TotalBytes int64 `json:"total_bytes"`
	AvgBytes   int64 `json:"avg_bytes"`
}

func Output(result *stats.Result, format string) error {
	fmt.Println()
	fmt.Println()

	switch format {
	case "json":
		return outputJSON(result)
	case "text":
		fallthrough
	default:
		return outputText(result)
	}
}

func outputText(result *stats.Result) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)

	latency := result.LatencyStats()
	totalTime := result.TotalTime()

	fmt.Println("=== HTTP Benchmark Results ===")
	fmt.Println()

	fmt.Fprintln(w, "Metric\tValue")
	fmt.Fprintln(w, "------\t-----")
	fmt.Fprintf(w, "Total Time\t%s\n", totalTime.Round(time.Millisecond))
	fmt.Fprintf(w, "Total Requests\t%d\n", result.TotalRequests)
	fmt.Fprintf(w, "Successful Requests\t%d\n", result.SuccessCount)
	fmt.Fprintf(w, "Failed Requests\t%d\n", result.ErrorCount)
	fmt.Fprintf(w, "Success Rate\t%.2f%%\n", result.SuccessRate())
	fmt.Fprintf(w, "Average QPS\t%.2f\n", result.AverageQPS())
	fmt.Fprintf(w, "Peak QPS\t%.2f\n", result.PeakQPS)
	w.Flush()

	fmt.Println()
	fmt.Println("--- Latency Distribution ---")
	fmt.Fprintln(w, "Percentile\tLatency")
	fmt.Fprintln(w, "----------\t-------")
	fmt.Fprintf(w, "Min\t%s\n", latency.Min.Round(time.Microsecond))
	fmt.Fprintf(w, "P50 (Median)\t%s\n", latency.P50.Round(time.Microsecond))
	fmt.Fprintf(w, "P90\t%s\n", latency.P90.Round(time.Microsecond))
	fmt.Fprintf(w, "P95\t%s\n", latency.P95.Round(time.Microsecond))
	fmt.Fprintf(w, "P99\t%s\n", latency.P99.Round(time.Microsecond))
	fmt.Fprintf(w, "Max\t%s\n", latency.Max.Round(time.Microsecond))
	fmt.Fprintf(w, "Mean\t%s\n", latency.Mean.Round(time.Microsecond))
	w.Flush()

	fmt.Println()
	fmt.Println("--- Response Size ---")
	fmt.Fprintf(w, "Total Downloaded\t%s\n", formatBytes(result.TotalBytes))
	fmt.Fprintf(w, "Average Response Size\t%s\n", formatBytes(result.AvgResponseSize()))
	w.Flush()

	if len(result.Errors) > 0 {
		fmt.Println()
		fmt.Println("--- Error Breakdown ---")
		for _, item := range sortedMap(result.Errors) {
			fmt.Fprintf(w, "%s\t%d\n", item.Key, item.Value)
		}
		w.Flush()
	}

	if len(result.StatusCodes) > 0 {
		fmt.Println()
		fmt.Println("--- Status Codes ---")
		for _, item := range sortedIntMap(result.StatusCodes) {
			fmt.Fprintf(w, "%d\t%d\n", item.Key, item.Value)
		}
		w.Flush()
	}

	return nil
}

func outputJSON(result *stats.Result) error {
	latency := result.LatencyStats()

	report := JSONReport{
		StartTime:    result.StartTime,
		EndTime:      result.EndTime,
		TotalTimeMs:  result.TotalTime().Milliseconds(),
		TotalRequests: result.TotalRequests,
		SuccessCount: result.SuccessCount,
		ErrorCount:   result.ErrorCount,
		SuccessRate:  result.SuccessRate(),
		AverageQPS:   result.AverageQPS(),
		PeakQPS:      result.PeakQPS,
		Latency: LatencyReport{
			MinMs:  float64(latency.Min.Microseconds()) / 1000.0,
			MaxMs:  float64(latency.Max.Microseconds()) / 1000.0,
			MeanMs: float64(latency.Mean.Microseconds()) / 1000.0,
			P50Ms:  float64(latency.P50.Microseconds()) / 1000.0,
			P90Ms:  float64(latency.P90.Microseconds()) / 1000.0,
			P95Ms:  float64(latency.P95.Microseconds()) / 1000.0,
			P99Ms:  float64(latency.P99.Microseconds()) / 1000.0,
		},
		ResponseSize: ResponseReport{
			TotalBytes: result.TotalBytes,
			AvgBytes:   result.AvgResponseSize(),
		},
		Errors:      result.Errors,
		StatusCodes: convertIntMap(result.StatusCodes),
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

func convertIntMap(m map[int]int64) map[string]int64 {
	result := make(map[string]int64)
	for k, v := range m {
		result[fmt.Sprintf("%d", k)] = v
	}
	return result
}

func sortedMap(m map[string]int64) []struct {
	Key   string
	Value int64
} {
	type kv struct {
		Key   string
		Value int64
	}

	var items []kv
	for k, v := range m {
		items = append(items, kv{k, v})
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].Value > items[j].Value
	})

	result := make([]struct {
		Key   string
		Value int64
	}, len(items))
	for i, item := range items {
		result[i].Key = item.Key
		result[i].Value = item.Value
	}
	return result
}

func sortedIntMap(m map[int]int64) []struct {
	Key   int
	Value int64
} {
	type kv struct {
		Key   int
		Value int64
	}

	var items []kv
	for k, v := range m {
		items = append(items, kv{k, v})
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].Key < items[j].Key
	})

	result := make([]struct {
		Key   int
		Value int64
	}, len(items))
	for i, item := range items {
		result[i].Key = item.Key
		result[i].Value = item.Value
	}
	return result
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
