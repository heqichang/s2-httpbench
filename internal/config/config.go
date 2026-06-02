package config

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
)

type Config struct {
	URL           string
	Method        string
	Headers       map[string]string
	Body          string
	BodyFile      string
	Requests      int
	Concurrency   int
	Duration      time.Duration
	RPS           int
	OutputFormat  string
	Timeout       time.Duration
	DisableKeepAlives bool
}

type headerFlag []string

func (h *headerFlag) String() string {
	return strings.Join(*h, ", ")
}

func (h *headerFlag) Set(value string) error {
	*h = append(*h, value)
	return nil
}

func Parse() (*Config, error) {
	var (
		nFlag        = flag.Int("n", 0, "Total number of requests (mutually exclusive with -d)")
		cFlag        = flag.Int("c", 50, "Number of concurrent connections")
		dFlag        = flag.Duration("d", 0, "Duration of test (e.g., 30s, 1m)")
		mFlag        = flag.String("m", "GET", "HTTP method")
		bFlag        = flag.String("b", "", "Request body (string or @filename)")
		rpsFlag      = flag.Int("rps", 0, "Target requests per second (0 = unlimited)")
		outputFlag   = flag.String("output", "text", "Output format: text|json")
		timeoutFlag  = flag.Duration("timeout", 30*time.Second, "Request timeout")
		noKeepAlive  = flag.Bool("no-keepalive", false, "Disable HTTP keep-alive")
		headers      headerFlag
	)

	flag.Var(&headers, "H", "Custom header (can be used multiple times)")
	flag.Usage = usage

	urlStr := findURL(os.Args[1:])
	if urlStr == "" {
		return nil, fmt.Errorf("url is required")
	}

	if _, err := url.ParseRequestURI(urlStr); err != nil {
		return nil, fmt.Errorf("invalid url: %w", err)
	}

	flag.CommandLine.Parse(reorderArgs(os.Args[1:], urlStr))

	if *nFlag > 0 && *dFlag > 0 {
		return nil, fmt.Errorf("-n and -d are mutually exclusive")
	}

	if *nFlag <= 0 && *dFlag <= 0 {
		*dFlag = 10 * time.Second
	}

	if *cFlag < 1 {
		*cFlag = 1
	}

	if *outputFlag != "text" && *outputFlag != "json" {
		return nil, fmt.Errorf("invalid output format: %s (use text or json)", *outputFlag)
	}

	headerMap := make(map[string]string)
	for _, h := range headers {
		parts := strings.SplitN(h, ":", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid header format: %s (expected Key: Value)", h)
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		headerMap[key] = value
	}

	body := ""
	bodyFile := ""
	if *bFlag != "" {
		if strings.HasPrefix(*bFlag, "@") {
			bodyFile = (*bFlag)[1:]
			content, err := os.ReadFile(bodyFile)
			if err != nil {
				return nil, fmt.Errorf("failed to read body file: %w", err)
			}
			body = string(content)
		} else {
			body = *bFlag
		}
	}

	return &Config{
		URL:              urlStr,
		Method:           strings.ToUpper(*mFlag),
		Headers:          headerMap,
		Body:             body,
		BodyFile:         bodyFile,
		Requests:         *nFlag,
		Concurrency:      *cFlag,
		Duration:         *dFlag,
		RPS:              *rpsFlag,
		OutputFormat:     *outputFlag,
		Timeout:          *timeoutFlag,
		DisableKeepAlives: *noKeepAlive,
	}, nil
}

func usage() {
	fmt.Fprintf(os.Stderr, `httpbench - Lightweight HTTP benchmarking tool

Usage: httpbench <url> [options]

Options:
  -n <number>      Total number of requests (mutually exclusive with -d)
  -c <number>      Number of concurrent connections (default: 50)
  -d <duration>    Duration of test (e.g., 30s, 1m) (default: 10s)
  -m <method>      HTTP method (default: GET)
  -H "Key: Value"  Custom header (can be used multiple times)
  -b <body>        Request body (string or @filename)
  --rps <number>   Target requests per second (0 = unlimited)
  --output <fmt>   Output format: text|json (default: text)
  --timeout <dur>  Request timeout (default: 30s)
  --no-keepalive   Disable HTTP keep-alive

Examples:
  httpbench http://example.com -d 30s -c 100
  httpbench http://api.example.com -n 10000 -c 50 --rps 500
  httpbench http://api.example.com/post -m POST -b '{"key":"value"}' -H "Content-Type: application/json"
`)
}

func findURL(args []string) string {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			if _, err := url.ParseRequestURI(arg); err == nil {
				return arg
			}
		}
	}
	return ""
}

func reorderArgs(args []string, urlStr string) []string {
	var result []string
	urlFound := false
	for _, arg := range args {
		if arg == urlStr && !urlFound {
			urlFound = true
			continue
		}
		result = append(result, arg)
	}
	return result
}
