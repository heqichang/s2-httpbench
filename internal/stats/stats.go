package stats

import (
	"sort"
	"sync"
	"time"
)

type Result struct {
	StartTime    time.Time
	EndTime      time.Time
	TotalRequests int64
	SuccessCount int64
	ErrorCount   int64
	TotalBytes   int64
	Latencies    []time.Duration
	Errors       map[string]int64
	StatusCodes  map[int]int64
	QPSHistory   []float64
	PeakQPS      float64
}

type Collector struct {
	mu           sync.Mutex
	startTime    time.Time
	results      *Result
	lastCount    int64
	lastTime     time.Time
}

func NewCollector() *Collector {
	return &Collector{
		startTime: time.Now(),
		results: &Result{
			StartTime:   time.Now(),
			Latencies:   make([]time.Duration, 0),
			Errors:      make(map[string]int64),
			StatusCodes: make(map[int]int64),
			QPSHistory:  make([]float64, 0),
		},
		lastCount: 0,
		lastTime:  time.Now(),
	}
}

func (c *Collector) Record(latency time.Duration, statusCode int, bytes int64, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.results.TotalRequests++
	c.results.TotalBytes += bytes

	if err != nil {
		c.results.ErrorCount++
		errType := classifyError(err)
		c.results.Errors[errType]++
		return
	}

	c.results.StatusCodes[statusCode]++

	if statusCode >= 400 {
		c.results.ErrorCount++
		errType := classifyStatusCode(statusCode)
		c.results.Errors[errType]++
	} else {
		c.results.SuccessCount++
	}

	c.results.Latencies = append(c.results.Latencies, latency)
}

func (c *Collector) RecordQPS() {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(c.lastTime).Seconds()
	if elapsed > 0 {
		count := c.results.TotalRequests - c.lastCount
		qps := float64(count) / elapsed
		c.results.QPSHistory = append(c.results.QPSHistory, qps)
		if qps > c.results.PeakQPS {
			c.results.PeakQPS = qps
		}
	}
	c.lastCount = c.results.TotalRequests
	c.lastTime = now
}

func (c *Collector) GetSnapshot() *Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	avgLatency := time.Duration(0)
	if len(c.results.Latencies) > 0 {
		total := time.Duration(0)
		for _, l := range c.results.Latencies {
			total += l
		}
		avgLatency = total / time.Duration(len(c.results.Latencies))
	}

	return &Snapshot{
		TotalRequests: c.results.TotalRequests,
		SuccessCount:  c.results.SuccessCount,
		ErrorCount:    c.results.ErrorCount,
		AvgLatency:    avgLatency,
		CurrentQPS:    c.calculateCurrentQPS(),
		Elapsed:       time.Since(c.startTime),
	}
}

func (c *Collector) calculateCurrentQPS() float64 {
	elapsed := time.Since(c.lastTime).Seconds()
	if elapsed <= 0 {
		return 0
	}
	count := c.results.TotalRequests - c.lastCount
	return float64(count) / elapsed
}

func (c *Collector) Finalize() *Result {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.results.EndTime = time.Now()
	return c.results
}

type Snapshot struct {
	TotalRequests int64
	SuccessCount  int64
	ErrorCount    int64
	AvgLatency    time.Duration
	CurrentQPS    float64
	Elapsed       time.Duration
}

func (r *Result) TotalTime() time.Duration {
	return r.EndTime.Sub(r.StartTime)
}

func (r *Result) AverageQPS() float64 {
	elapsed := r.TotalTime().Seconds()
	if elapsed <= 0 {
		return 0
	}
	return float64(r.TotalRequests) / elapsed
}

func (r *Result) SuccessRate() float64 {
	if r.TotalRequests == 0 {
		return 0
	}
	return float64(r.SuccessCount) / float64(r.TotalRequests) * 100
}

func (r *Result) AvgResponseSize() int64 {
	if r.TotalRequests == 0 {
		return 0
	}
	return r.TotalBytes / r.TotalRequests
}

func (r *Result) LatencyStats() LatencyStats {
	if len(r.Latencies) == 0 {
		return LatencyStats{}
	}

	sort.Slice(r.Latencies, func(i, j int) bool {
		return r.Latencies[i] < r.Latencies[j]
	})

	n := len(r.Latencies)
	total := time.Duration(0)
	for _, l := range r.Latencies {
		total += l
	}

	return LatencyStats{
		Min:    r.Latencies[0],
		Max:    r.Latencies[n-1],
		Mean:   total / time.Duration(n),
		P50:    percentile(r.Latencies, 50),
		P90:    percentile(r.Latencies, 90),
		P95:    percentile(r.Latencies, 95),
		P99:    percentile(r.Latencies, 99),
	}
}

type LatencyStats struct {
	Min  time.Duration
	Max  time.Duration
	Mean time.Duration
	P50  time.Duration
	P90  time.Duration
	P95  time.Duration
	P99  time.Duration
}

func percentile(sorted []time.Duration, p int) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	index := (len(sorted) * p) / 100
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	return sorted[index]
}

func classifyError(err error) string {
	errStr := err.Error()
	switch {
	case containsAny(errStr, "timeout", "deadline exceeded"):
		return "timeout"
	case containsAny(errStr, "connection refused", "dial tcp"):
		return "connection_error"
	case containsAny(errStr, "tls", "x509"):
		return "tls_error"
	case containsAny(errStr, "reset", "broken pipe"):
		return "connection_reset"
	default:
		return "other_error"
	}
}

func classifyStatusCode(code int) string {
	switch {
	case code >= 500:
		return "5xx_error"
	case code >= 400:
		return "4xx_error"
	default:
		return "other"
	}
}

func containsAny(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if contains(s, sub) {
			return true
		}
	}
	return false
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
