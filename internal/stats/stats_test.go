package stats

import (
	"math"
	"testing"
	"time"
)

func TestPercentile_KnownDistribution(t *testing.T) {
	latencies := make([]time.Duration, 100)
	for i := 0; i < 100; i++ {
		latencies[i] = time.Duration(i+1) * time.Millisecond
	}

	p50 := percentile(latencies, 50)
	p90 := percentile(latencies, 90)
	p95 := percentile(latencies, 95)
	p99 := percentile(latencies, 99)

	t.Logf("P50=%v, P90=%v, P95=%v, P99=%v", p50, p90, p95, p99)

	nearestRank := func(sorted []time.Duration, p int) time.Duration {
		n := len(sorted)
		rank := int(math.Ceil(float64(p) / 100.0 * float64(n)))
		if rank < 1 {
			rank = 1
		}
		if rank > n {
			rank = n
		}
		return sorted[rank-1]
	}

	expectedP50 := nearestRank(latencies, 50)
	expectedP90 := nearestRank(latencies, 90)
	expectedP95 := nearestRank(latencies, 95)
	expectedP99 := nearestRank(latencies, 99)

	if p50 != expectedP50 {
		t.Errorf("P50: got %v, want %v (nearest-rank) — off-by-one bug in percentile()", p50, expectedP50)
	}
	if p90 != expectedP90 {
		t.Errorf("P90: got %v, want %v (nearest-rank) — off-by-one bug in percentile()", p90, expectedP90)
	}
	if p95 != expectedP95 {
		t.Errorf("P95: got %v, want %v (nearest-rank) — off-by-one bug in percentile()", p95, expectedP95)
	}
	if p99 != expectedP99 {
		t.Errorf("P99: got %v, want %v (nearest-rank) — off-by-one bug in percentile()", p99, expectedP99)
	}
}

func TestPercentile_SmallDataset(t *testing.T) {
	latencies := []time.Duration{
		1 * time.Millisecond,
		2 * time.Millisecond,
		3 * time.Millisecond,
		4 * time.Millisecond,
		5 * time.Millisecond,
		6 * time.Millisecond,
		7 * time.Millisecond,
		8 * time.Millisecond,
		9 * time.Millisecond,
		10 * time.Millisecond,
	}

	p50 := percentile(latencies, 50)
	p99 := percentile(latencies, 99)

	t.Logf("10 values [1..10ms]: P50=%v, P99=%v", p50, p99)

	if p99 != latencies[len(latencies)-1] {
		t.Errorf("P99 of 10 values should be max, got %v, want %v", p99, latencies[len(latencies)-1])
	}

	if p50 < latencies[0] || p50 > latencies[len(latencies)-1] {
		t.Errorf("P50 out of range: %v", p50)
	}
}

func TestPercentile_Empty(t *testing.T) {
	result := percentile([]time.Duration{}, 50)
	if result != 0 {
		t.Errorf("empty slice should return 0, got %v", result)
	}
}

func TestPercentile_SingleValue(t *testing.T) {
	vals := []time.Duration{5 * time.Millisecond}
	for _, p := range []int{50, 90, 95, 99} {
		got := percentile(vals, p)
		if got != 5*time.Millisecond {
			t.Errorf("P%d of single value: got %v, want 5ms", p, got)
		}
	}
}

func TestPercentile_TwoValues(t *testing.T) {
	vals := []time.Duration{10 * time.Millisecond, 20 * time.Millisecond}
	p50 := percentile(vals, 50)
	t.Logf("Two values [10,20ms]: P50=%v", p50)
	if p50 != 20*time.Millisecond {
		t.Errorf("P50 of [10,20]: got %v, want 20ms (current impl: index=1)", p50)
	}
}

func TestCollector_RecordSuccess(t *testing.T) {
	c := NewCollector()

	c.Record(10*time.Millisecond, 200, 1024, nil)
	c.Record(20*time.Millisecond, 200, 2048, nil)
	c.Record(30*time.Millisecond, 200, 512, nil)

	result := c.Finalize()

	if result.TotalRequests != 3 {
		t.Errorf("TotalRequests: got %d, want 3", result.TotalRequests)
	}
	if result.SuccessCount != 3 {
		t.Errorf("SuccessCount: got %d, want 3", result.SuccessCount)
	}
	if result.ErrorCount != 0 {
		t.Errorf("ErrorCount: got %d, want 0", result.ErrorCount)
	}
	if result.TotalBytes != 1024+2048+512 {
		t.Errorf("TotalBytes: got %d, want %d", result.TotalBytes, 1024+2048+512)
	}
}

func TestCollector_RecordErrors(t *testing.T) {
	c := NewCollector()

	c.Record(10*time.Millisecond, 200, 1024, nil)
	c.Record(5*time.Millisecond, 0, 0, &testError{msg: "connection refused"})
	c.Record(15*time.Millisecond, 500, 256, nil)

	result := c.Finalize()

	if result.TotalRequests != 3 {
		t.Errorf("TotalRequests: got %d, want 3", result.TotalRequests)
	}
	if result.SuccessCount != 1 {
		t.Errorf("SuccessCount: got %d, want 1", result.SuccessCount)
	}
	if result.ErrorCount != 2 {
		t.Errorf("ErrorCount: got %d, want 2", result.ErrorCount)
	}
	if result.StatusCodes[200] != 1 {
		t.Errorf("StatusCodes[200]: got %d, want 1", result.StatusCodes[200])
	}
	if result.StatusCodes[500] != 1 {
		t.Errorf("StatusCodes[500]: got %d, want 1", result.StatusCodes[500])
	}
}

func TestCollector_LatencyNotRecordedForConnectionErrors(t *testing.T) {
	c := NewCollector()

	c.Record(10*time.Millisecond, 200, 1024, nil)
	c.Record(5000*time.Millisecond, 0, 0, &testError{msg: "timeout"})
	c.Record(20*time.Millisecond, 200, 1024, nil)

	result := c.Finalize()

	if len(result.Latencies) != 2 {
		t.Errorf("Latencies count: got %d, want 2 (connection errors excluded)", len(result.Latencies))
	}

	stats := result.LatencyStats()
	if stats.Max == 5000*time.Millisecond {
		t.Error("BUG: timeout latency (5s) should not appear in latency stats, but it does")
	}
}

func TestCollector_LatencyRecordedForHTTPErrors(t *testing.T) {
	c := NewCollector()

	c.Record(10*time.Millisecond, 200, 1024, nil)
	c.Record(100*time.Millisecond, 500, 256, nil)

	result := c.Finalize()

	if len(result.Latencies) != 2 {
		t.Errorf("Latencies count: got %d, want 2 (HTTP errors included)", len(result.Latencies))
	}
}

func TestCollector_AvgResponseSize(t *testing.T) {
	c := NewCollector()

	c.Record(10*time.Millisecond, 200, 1000, nil)
	c.Record(10*time.Millisecond, 200, 2000, nil)
	c.Record(5*time.Millisecond, 0, 0, &testError{msg: "connection refused"})

	result := c.Finalize()

	avg := result.AvgResponseSize()
	expectedByTotal := int64(3000 / 3)
	if avg != expectedByTotal {
		t.Errorf("AvgResponseSize: got %d, want %d (TotalBytes/TotalRequests, not TotalBytes/SuccessCount)",
			avg, expectedByTotal)
	}

	successAvg := result.TotalBytes / result.SuccessCount
	t.Logf("AvgResponseSize (per total): %d, AvgResponseSize (per success): %d", avg, successAvg)
}

func TestLatencyStats_SortedCorrectly(t *testing.T) {
	c := NewCollector()

	durations := []time.Duration{
		50 * time.Millisecond,
		10 * time.Millisecond,
		30 * time.Millisecond,
		20 * time.Millisecond,
		40 * time.Millisecond,
	}
	for _, d := range durations {
		c.Record(d, 200, 100, nil)
	}

	result := c.Finalize()
	stats := result.LatencyStats()

	if stats.Min != 10*time.Millisecond {
		t.Errorf("Min: got %v, want 10ms", stats.Min)
	}
	if stats.Max != 50*time.Millisecond {
		t.Errorf("Max: got %v, want 50ms", stats.Max)
	}
	if stats.Mean != 30*time.Millisecond {
		t.Errorf("Mean: got %v, want 30ms", stats.Mean)
	}
}

func TestResult_SuccessRate(t *testing.T) {
	c := NewCollector()
	c.Record(10*time.Millisecond, 200, 100, nil)
	c.Record(10*time.Millisecond, 200, 100, nil)
	c.Record(10*time.Millisecond, 500, 100, nil)

	result := c.Finalize()
	rate := result.SuccessRate()
	expected := 100.0 * 2.0 / 3.0
	if math.Abs(rate-expected) > 0.01 {
		t.Errorf("SuccessRate: got %.2f, want %.2f", rate, expected)
	}
}

func TestResult_SuccessRateZero(t *testing.T) {
	r := &Result{}
	if r.SuccessRate() != 0 {
		t.Errorf("SuccessRate with 0 requests should be 0, got %f", r.SuccessRate())
	}
}

func TestCollector_QPSHistory(t *testing.T) {
	c := NewCollector()

	for i := 0; i < 100; i++ {
		c.Record(time.Millisecond, 200, 100, nil)
	}

	c.RecordQPS()
	time.Sleep(100 * time.Millisecond)

	for i := 0; i < 50; i++ {
		c.Record(time.Millisecond, 200, 100, nil)
	}

	c.RecordQPS()

	result := c.Finalize()
	if len(result.QPSHistory) < 1 {
		t.Errorf("QPSHistory length: got %d, want at least 1", len(result.QPSHistory))
	}
	t.Logf("QPSHistory: %v", result.QPSHistory)
}

func TestClassifyError(t *testing.T) {
	tests := []struct {
		errMsg string
		want   string
	}{
		{"context deadline exceeded", "timeout"},
		{"read timeout", "timeout"},
		{"dial tcp 127.0.0.1:80: connection refused", "connection_error"},
		{"tls: handshake failure", "tls_error"},
		{"x509: certificate error", "tls_error"},
		{"connection reset by peer", "connection_reset"},
		{"broken pipe", "connection_reset"},
		{"something else", "other_error"},
	}

	for _, tt := range tests {
		got := classifyError(&testError{msg: tt.errMsg})
		if got != tt.want {
			t.Errorf("classifyError(%q): got %q, want %q", tt.errMsg, got, tt.want)
		}
	}
}

func TestClassifyStatusCode(t *testing.T) {
	tests := []struct {
		code int
		want string
	}{
		{400, "4xx_error"},
		{404, "4xx_error"},
		{500, "5xx_error"},
		{503, "5xx_error"},
	}
	for _, tt := range tests {
		got := classifyStatusCode(tt.code)
		if got != tt.want {
			t.Errorf("classifyStatusCode(%d): got %q, want %q", tt.code, got, tt.want)
		}
	}
}

type testError struct {
	msg string
}

func (e *testError) Error() string {
	return e.msg
}

func BenchmarkCollectorRecord(b *testing.B) {
	c := NewCollector()
	latency := 10 * time.Millisecond

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Record(latency, 200, 1024, nil)
	}
}

func BenchmarkCollectorRecordParallel(b *testing.B) {
	c := NewCollector()
	latency := 10 * time.Millisecond

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			c.Record(latency, 200, 1024, nil)
		}
	})
}

func BenchmarkCollectorFinalize(b *testing.B) {
	for i := 0; i < b.N; i++ {
		c := NewCollector()
		for j := 0; j < 10000; j++ {
			c.Record(time.Duration(j%100+1)*time.Millisecond, 200, 1024, nil)
		}
		c.Finalize()
	}
}
