package server

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"websocket-test/collector"
	"websocket-test/model"
)

// Config holds server configuration.
type Config struct {
	Addr      string
	Hub       *Hub
	Collector *collector.Collector
	StaticDir string
}

// Run starts the HTTP server and the snapshot relay from collector to hub.
func Run(ctx context.Context, cfg Config) error {
	mux := http.NewServeMux()

	// WebSocket endpoint
	mux.HandleFunc("/ws", WSHandler(cfg.Hub))

	// Static files
	fs := http.FileServer(http.Dir(cfg.StaticDir))
	mux.Handle("/", fs)

	// Relay snapshots from collector to hub
	ch := cfg.Collector.Subscribe()
	go func() {
		defer cfg.Collector.Unsubscribe(ch)
		for {
			select {
			case <-ctx.Done():
				return
			case snap, ok := <-ch:
				if !ok {
					return
				}
				cfg.Hub.Broadcast(snap)
				logSnapshot(snap)
			}
		}
	}()

	srv := &http.Server{
		Addr:    cfg.Addr,
		Handler: mux,
	}

	// Graceful shutdown
	go func() {
		<-ctx.Done()
		srv.Shutdown(context.Background())
	}()

	log.Printf("[server] listening on %s", cfg.Addr)
	fmt.Printf("Dashboard: http://localhost%s\n", cfg.Addr)

	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}

func logSnapshot(snap model.Snapshot) {
	log.Printf("[snapshot] PID=%d threads=%d goroutines=%d rss=%dKB cpu=%.1f%%",
		snap.TargetPID,
		len(snap.OSThreads),
		len(snap.Goroutines),
		snap.Process.RSS/1024,
		snap.Process.CPUPercent,
	)
	if snap.Error != "" {
		log.Printf("[snapshot] error: %s", snap.Error)
	}
}
