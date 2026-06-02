package bench

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/httpbench/httpbench/internal/config"
	"github.com/httpbench/httpbench/internal/stats"
)

type Benchmarker struct {
	cfg       *config.Config
	client    *http.Client
	collector *stats.Collector
	stopChan  chan struct{}
	stopped   int32
}

func New(cfg *config.Config) *Benchmarker {
	transport := &http.Transport{
		MaxIdleConns:        cfg.Concurrency,
		MaxIdleConnsPerHost: cfg.Concurrency,
		IdleConnTimeout:     90 * time.Second,
		DisableKeepAlives:   cfg.DisableKeepAlives,
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   cfg.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return &Benchmarker{
		cfg:       cfg,
		client:    client,
		collector: stats.NewCollector(),
		stopChan:  make(chan struct{}),
	}
}

func (b *Benchmarker) Stop() {
	if atomic.CompareAndSwapInt32(&b.stopped, 0, 1) {
		close(b.stopChan)
	}
}

func (b *Benchmarker) Run() (*stats.Result, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go b.startProgressReporter()

	go b.startQPSRecorder()

	var wg sync.WaitGroup
	var requestCount int64

	req, err := b.buildRequest()
	if err != nil {
		return nil, err
	}

	var rateLimiter <-chan time.Time
	if b.cfg.RPS > 0 {
		ticker := time.NewTicker(time.Second / time.Duration(b.cfg.RPS))
		defer ticker.Stop()
		rateLimiter = ticker.C
	}

	sem := make(chan struct{}, b.cfg.Concurrency)

	if b.cfg.Requests > 0 {
	loop:
		for i := 0; i < b.cfg.Requests; i++ {
			select {
			case <-b.stopChan:
				break loop
			default:
			}

			if rateLimiter != nil {
				select {
				case <-rateLimiter:
				case <-b.stopChan:
					break loop
				}
			}

			sem <- struct{}{}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				b.doRequest(req.Clone(ctx))
			}()
		}
	} else {
		deadline := time.After(b.cfg.Duration)
		for {
			select {
			case <-b.stopChan:
				goto done
			case <-deadline:
				goto done
			default:
			}

			if rateLimiter != nil {
				<-rateLimiter
			}

			sem <- struct{}{}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				b.doRequest(req.Clone(ctx))
				atomic.AddInt64(&requestCount, 1)
			}()
		}
	}

done:
	wg.Wait()

	return b.collector.Finalize(), nil
}

func (b *Benchmarker) buildRequest() (*http.Request, error) {
	var body io.Reader
	if b.cfg.Body != "" {
		body = bytes.NewBufferString(b.cfg.Body)
	}

	req, err := http.NewRequest(b.cfg.Method, b.cfg.URL, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	for key, value := range b.cfg.Headers {
		req.Header.Set(key, value)
	}

	return req, nil
}

func (b *Benchmarker) doRequest(req *http.Request) {
	start := time.Now()

	resp, err := b.client.Do(req)
	latency := time.Since(start)

	if err != nil {
		b.collector.Record(latency, 0, 0, err)
		return
	}
	defer resp.Body.Close()

	bytes, err := io.Copy(io.Discard, resp.Body)
	if err != nil {
		b.collector.Record(latency, resp.StatusCode, 0, err)
		return
	}

	b.collector.Record(latency, resp.StatusCode, bytes, nil)
}

func (b *Benchmarker) startProgressReporter() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-b.stopChan:
			b.printProgress()
			return
		case <-ticker.C:
			b.printProgress()
		}
	}
}

func (b *Benchmarker) printProgress() {
	snap := b.collector.GetSnapshot()

	var totalStr string
	if b.cfg.Requests > 0 {
		progress := float64(snap.TotalRequests) / float64(b.cfg.Requests) * 100
		totalStr = fmt.Sprintf("%d/%d (%.1f%%)", snap.TotalRequests, b.cfg.Requests, progress)
	} else {
		remaining := b.cfg.Duration - snap.Elapsed
		if remaining < 0 {
			remaining = 0
		}
		totalStr = fmt.Sprintf("%d (remaining: %s)", snap.TotalRequests, remaining.Round(time.Second))
	}

	fmt.Printf("\rQPS: %8.1f | Requests: %s | Errors: %d | Avg Latency: %s",
		snap.CurrentQPS,
		totalStr,
		snap.ErrorCount,
		snap.AvgLatency.Round(time.Millisecond),
	)
}

func (b *Benchmarker) startQPSRecorder() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-b.stopChan:
			return
		case <-ticker.C:
			b.collector.RecordQPS()
		}
	}
}
