package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"websocket-test/collector"
	"websocket-test/server"
)

func main() {
	pid := flag.Int("pid", 0, "Target Go process PID")
	pprofBase := flag.String("pprof", "http://localhost:6060", "pprof base URL of the target process")
	addr := flag.String("addr", ":8080", "HTTP listen address for the dashboard")
	interval := flag.Duration("interval", 2*time.Second, "Polling interval")
	flag.Parse()

	if *pid == 0 {
		fmt.Fprintln(os.Stderr, "Usage: go run main.go -pid <PID> [-pprof http://localhost:6060] [-addr :8080] [-interval 2s]")
		fmt.Fprintln(os.Stderr, "  -pid is required: the PID of the target Go process to monitor")
		os.Exit(1)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle signals for graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		log.Printf("Received %v, shutting down...", sig)
		cancel()
	}()

	// Start collector
	col := collector.New(*pid, *pprofBase, *interval)
	go col.Run(ctx)

	// Start server
	hub := server.NewHub()
	cfg := server.Config{
		Addr:      *addr,
		Hub:       hub,
		Collector: col,
		StaticDir: "static",
	}

	fmt.Printf("Go Process Visualizer\n")
	fmt.Printf("  Target PID: %d\n", *pid)
	fmt.Printf("  pprof URL:  %s\n", *pprofBase)
	fmt.Printf("  Interval:   %s\n", *interval)

	if err := server.Run(ctx, cfg); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
