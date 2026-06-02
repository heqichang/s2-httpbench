package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/httpbench/httpbench/internal/bench"
	"github.com/httpbench/httpbench/internal/config"
	"github.com/httpbench/httpbench/internal/report"
)

func main() {
	cfg, err := config.Parse()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	b := bench.New(cfg)

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		b.Stop()
	}()

	results, err := b.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if err := report.Output(results, cfg.OutputFormat); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
