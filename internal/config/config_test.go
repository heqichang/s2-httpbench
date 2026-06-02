package config

import (
	"flag"
	"os"
	"testing"
	"time"
)

func resetFlags() {
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
}

func TestParse_BasicGET(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com"}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.URL != "http://example.com" {
		t.Errorf("URL: got %q, want %q", cfg.URL, "http://example.com")
	}
	if cfg.Method != "GET" {
		t.Errorf("Method: got %q, want GET", cfg.Method)
	}
	if cfg.Concurrency != 50 {
		t.Errorf("Concurrency: got %d, want 50", cfg.Concurrency)
	}
	if cfg.Duration != 10*time.Second {
		t.Errorf("Duration default: got %v, want 10s", cfg.Duration)
	}
}

func TestParse_Concurrency(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com", "-c", "100"}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.Concurrency != 100 {
		t.Errorf("Concurrency: got %d, want 100", cfg.Concurrency)
	}
}

func TestParse_ConcurrencyZero(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com", "-c", "0"}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.Concurrency != 1 {
		t.Errorf("Concurrency (clamped from 0): got %d, want 1", cfg.Concurrency)
	}
}

func TestParse_RPS(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com", "-rps", "500"}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.RPS != 500 {
		t.Errorf("RPS: got %d, want 500", cfg.RPS)
	}
}

func TestParse_RPSUnlimited(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com"}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.RPS != 0 {
		t.Errorf("RPS default: got %d, want 0 (unlimited)", cfg.RPS)
	}
}

func TestParse_POSTMethod(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com/api", "-m", "POST"}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.Method != "POST" {
		t.Errorf("Method: got %q, want POST", cfg.Method)
	}
}

func TestParse_MethodCaseInsensitive(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com/api", "-m", "post"}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.Method != "POST" {
		t.Errorf("Method should be uppercased: got %q, want POST", cfg.Method)
	}
}

func TestParse_CustomHeaders(t *testing.T) {
	resetFlags()
	os.Args = []string{
		"httpbench",
		"http://example.com",
		"-H", "Content-Type: application/json",
		"-H", "Authorization: Bearer token123",
	}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.Headers["Content-Type"] != "application/json" {
		t.Errorf("Content-Type header: got %q", cfg.Headers["Content-Type"])
	}
	if cfg.Headers["Authorization"] != "Bearer token123" {
		t.Errorf("Authorization header: got %q", cfg.Headers["Authorization"])
	}
}

func TestParse_InvalidHeader(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com", "-H", "InvalidHeader"}
	_, err := Parse()
	if err == nil {
		t.Error("expected error for invalid header format")
	}
}

func TestParse_BodyString(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com", "-m", "POST", "-b", `{"key":"value"}`}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.Body != `{"key":"value"}` {
		t.Errorf("Body: got %q", cfg.Body)
	}
}

func TestParse_BodyFile(t *testing.T) {
	resetFlags()
	tmpFile, err := os.CreateTemp("", "body_*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpFile.Name())

	content := `{"hello":"world"}`
	tmpFile.WriteString(content)
	tmpFile.Close()

	os.Args = []string{"httpbench", "http://example.com", "-m", "POST", "-b", "@" + tmpFile.Name()}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.Body != content {
		t.Errorf("Body from file: got %q, want %q", cfg.Body, content)
	}
	if cfg.BodyFile != tmpFile.Name() {
		t.Errorf("BodyFile: got %q, want %q", cfg.BodyFile, tmpFile.Name())
	}
}

func TestParse_NAndDMutuallyExclusive(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com", "-n", "1000", "-d", "10s"}
	_, err := Parse()
	if err == nil {
		t.Error("expected error for -n and -d together")
	}
}

func TestParse_DefaultDuration(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com"}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.Duration != 10*time.Second {
		t.Errorf("Default duration: got %v, want 10s", cfg.Duration)
	}
	if cfg.Requests != 0 {
		t.Errorf("Requests should be 0 when using duration: got %d", cfg.Requests)
	}
}

func TestParse_RequestCount(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com", "-n", "1000"}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.Requests != 1000 {
		t.Errorf("Requests: got %d, want 1000", cfg.Requests)
	}
	if cfg.Duration != 0 {
		t.Errorf("Duration should be 0 when using -n: got %v", cfg.Duration)
	}
}

func TestParse_OutputFormat(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com", "-output", "json"}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.OutputFormat != "json" {
		t.Errorf("OutputFormat: got %q, want json", cfg.OutputFormat)
	}
}

func TestParse_InvalidOutputFormat(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com", "-output", "xml"}
	_, err := Parse()
	if err == nil {
		t.Error("expected error for invalid output format")
	}
}

func TestParse_NoURL(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench"}
	_, err := Parse()
	if err == nil {
		t.Error("expected error when no URL provided")
	}
}

func TestParse_InvalidURL(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "not-a-url"}
	_, err := Parse()
	if err == nil {
		t.Error("expected error for invalid URL")
	}
}

func TestParse_Timeout(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com", "-timeout", "5s"}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.Timeout != 5*time.Second {
		t.Errorf("Timeout: got %v, want 5s", cfg.Timeout)
	}
}

func TestParse_DisableKeepAlives(t *testing.T) {
	resetFlags()
	os.Args = []string{"httpbench", "http://example.com", "-no-keepalive"}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if !cfg.DisableKeepAlives {
		t.Error("DisableKeepAlives should be true")
	}
}

func TestParse_POSTWithBodyAndHeaders(t *testing.T) {
	resetFlags()
	os.Args = []string{
		"httpbench",
		"http://api.example.com/users",
		"-m", "POST",
		"-b", `{"name":"test"}`,
		"-H", "Content-Type: application/json",
		"-H", "X-Custom: value",
		"-c", "20",
		"-rps", "100",
	}
	cfg, err := Parse()
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	if cfg.Method != "POST" {
		t.Errorf("Method: got %q, want POST", cfg.Method)
	}
	if cfg.Body != `{"name":"test"}` {
		t.Errorf("Body: got %q", cfg.Body)
	}
	if cfg.Headers["Content-Type"] != "application/json" {
		t.Errorf("Content-Type: got %q", cfg.Headers["Content-Type"])
	}
	if cfg.Headers["X-Custom"] != "value" {
		t.Errorf("X-Custom: got %q", cfg.Headers["X-Custom"])
	}
	if cfg.Concurrency != 20 {
		t.Errorf("Concurrency: got %d, want 20", cfg.Concurrency)
	}
	if cfg.RPS != 100 {
		t.Errorf("RPS: got %d, want 100", cfg.RPS)
	}
}
