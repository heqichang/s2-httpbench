package bench

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/httpbench/httpbench/internal/config"
)

func TestBenchmarker_GET(t *testing.T) {
	var requests int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&requests, 1)
		if r.Method != "GET" {
			t.Errorf("Method: got %s, want GET", r.Method)
		}
		w.WriteHeader(200)
		w.Write([]byte("ok"))
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:         server.URL,
		Method:      "GET",
		Concurrency: 5,
		Requests:    50,
		RPS:         0,
		Timeout:     5 * time.Second,
	}

	b := New(cfg)
	result, err := b.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	if result.TotalRequests != 50 {
		t.Errorf("TotalRequests: got %d, want 50", result.TotalRequests)
	}
	if result.SuccessCount != 50 {
		t.Errorf("SuccessCount: got %d, want 50", result.SuccessCount)
	}
	if result.ErrorCount != 0 {
		t.Errorf("ErrorCount: got %d, want 0", result.ErrorCount)
	}
}

func TestBenchmarker_POST(t *testing.T) {
	var receivedMethod string
	var receivedBody string
	var receivedContentType string
	var once sync.Once

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() {
			receivedMethod = r.Method
			receivedContentType = r.Header.Get("Content-Type")
			buf := make([]byte, 1024)
			n, _ := r.Body.Read(buf)
			receivedBody = string(buf[:n])
		})
		w.WriteHeader(200)
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:         server.URL,
		Method:      "POST",
		Headers:     map[string]string{"Content-Type": "application/json"},
		Body:        `{"key":"value"}`,
		Requests:    5,
		Concurrency: 1,
		Timeout:     5 * time.Second,
	}

	b := New(cfg)
	result, err := b.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	if receivedMethod != "POST" {
		t.Errorf("Method: got %q, want POST", receivedMethod)
	}
	if receivedContentType != "application/json" {
		t.Errorf("Content-Type: got %q, want application/json", receivedContentType)
	}
	if receivedBody != `{"key":"value"}` {
		t.Errorf("Body: got %q, want {\"key\":\"value\"}", receivedBody)
	}
	if result.SuccessCount != 5 {
		t.Errorf("SuccessCount: got %d, want 5", result.SuccessCount)
	}
}

func TestBenchmarker_CustomHeaders(t *testing.T) {
	var receivedAuth string
	var once sync.Once

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() {
			receivedAuth = r.Header.Get("Authorization")
		})
		w.WriteHeader(200)
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:         server.URL,
		Method:      "GET",
		Headers:     map[string]string{"Authorization": "Bearer test123"},
		Requests:    3,
		Concurrency: 1,
		Timeout:     5 * time.Second,
	}

	b := New(cfg)
	_, err := b.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	if receivedAuth != "Bearer test123" {
		t.Errorf("Authorization header: got %q, want Bearer test123", receivedAuth)
	}
}

func TestBenchmarker_ConcurrencyLimit(t *testing.T) {
	var maxConcurrent int64
	var currentConcurrent int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.AddInt64(&currentConcurrent, 1)
		for {
			old := atomic.LoadInt64(&maxConcurrent)
			if cur <= old || atomic.CompareAndSwapInt64(&maxConcurrent, old, cur) {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
		atomic.AddInt64(&currentConcurrent, -1)
		w.WriteHeader(200)
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:         server.URL,
		Method:      "GET",
		Concurrency: 5,
		Requests:    20,
		Timeout:     10 * time.Second,
	}

	b := New(cfg)
	_, err := b.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	max := atomic.LoadInt64(&maxConcurrent)
	t.Logf("Max concurrent: %d (limit: 5)", max)
	if max > 5 {
		t.Errorf("Concurrency exceeded: max concurrent=%d, limit=5", max)
	}
}

func TestBenchmarker_RateLimiting(t *testing.T) {
	var requestCount int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&requestCount, 1)
		w.WriteHeader(200)
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:         server.URL,
		Method:      "GET",
		Concurrency: 10,
		Duration:    3 * time.Second,
		RPS:         50,
		Timeout:     5 * time.Second,
	}

	b := New(cfg)
	result, err := b.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	t.Logf("RPS limit=50, duration=3s, total requests=%d, average QPS=%.1f",
		result.TotalRequests, result.AverageQPS())

	upperBound := float64(50) * 3.0 * 1.3
	if float64(result.TotalRequests) > upperBound {
		t.Errorf("Rate limiting not effective: got %d requests, expected ~%d (50*3 with 30%% tolerance)",
			result.TotalRequests, int(upperBound))
	}
}

func TestBenchmarker_DurationMode(t *testing.T) {
	var requests int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&requests, 1)
		w.WriteHeader(200)
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:         server.URL,
		Method:      "GET",
		Concurrency: 5,
		Duration:    2 * time.Second,
		Timeout:     5 * time.Second,
	}

	start := time.Now()
	b := New(cfg)
	result, err := b.Run()
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	t.Logf("Duration=2s, actual elapsed=%v, requests=%d", elapsed, result.TotalRequests)

	if elapsed < 2*time.Second {
		t.Errorf("Test ended too early: %v", elapsed)
	}
	if elapsed > 4*time.Second {
		t.Errorf("Test ran too long: %v", elapsed)
	}
}

func TestBenchmarker_Stop(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(200)
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:         server.URL,
		Method:      "GET",
		Concurrency: 5,
		Duration:    30 * time.Second,
		Timeout:     5 * time.Second,
	}

	b := New(cfg)

	go func() {
		time.Sleep(500 * time.Millisecond)
		b.Stop()
	}()

	done := make(chan struct{})
	go func() {
		result, err := b.Run()
		if err != nil {
			t.Errorf("Run() error: %v", err)
		}
		t.Logf("Stopped after %d requests", result.TotalRequests)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop() did not terminate the benchmark within 5s")
	}
}

func TestBenchmarker_RequestCloneRace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 1024)
		r.Body.Read(buf)
		w.WriteHeader(200)
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:         server.URL,
		Method:      "POST",
		Headers:     map[string]string{"Content-Type": "application/json"},
		Body:        `{"test":"data"}`,
		Concurrency: 10,
		Requests:    100,
		Timeout:     5 * time.Second,
	}

	b := New(cfg)
	result, err := b.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	t.Logf("POST with body race test: %d requests, %d success, %d errors",
		result.TotalRequests, result.SuccessCount, result.ErrorCount)

	if result.ErrorCount > 0 {
		t.Errorf("Race condition may have caused errors: %d errors out of %d requests",
			result.ErrorCount, result.TotalRequests)
	}
}

func TestBenchmarker_ServerErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer server.Close()

	cfg := &config.Config{
		URL:         server.URL,
		Method:      "GET",
		Concurrency: 5,
		Requests:    20,
		Timeout:     5 * time.Second,
	}

	b := New(cfg)
	result, err := b.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}

	if result.SuccessCount != 0 {
		t.Errorf("SuccessCount: got %d, want 0 (all 500s)", result.SuccessCount)
	}
	if result.ErrorCount != 20 {
		t.Errorf("ErrorCount: got %d, want 20", result.ErrorCount)
	}
	if result.StatusCodes[500] != 20 {
		t.Errorf("StatusCodes[500]: got %d, want 20", result.StatusCodes[500])
	}
}

func TestBuildRequest_CloneConcurrentSafety(t *testing.T) {
	cfg := &config.Config{
		URL:     "http://localhost",
		Method:  "POST",
		Headers: map[string]string{"Content-Type": "application/json"},
		Body:    `{"hello":"world"}`,
	}

	b := New(cfg)
	req, err := b.buildRequest()
	if err != nil {
		t.Fatalf("buildRequest() error: %v", err)
	}

	var wg sync.WaitGroup
	const goroutines = 100
	errCount := int64(0)

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cloned := req.Clone(context.Background())
			if cloned.Body == nil {
				atomic.AddInt64(&errCount, 1)
			}
			if cloned.Header.Get("Content-Type") != "application/json" {
				atomic.AddInt64(&errCount, 1)
			}
		}()
	}

	wg.Wait()

	if errCount > 0 {
		t.Errorf("Race condition detected: %d/%d clones had issues", errCount, goroutines)
	}
}
