package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net"
	"net/http"
	_ "net/http/pprof"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// --- Error registry ---
type appError struct {
	Timestamp   time.Time `json:"timestamp"`
	GoroutineID int       `json:"goroutineId"`
	Function    string    `json:"function"`
	Message     string    `json:"message"`
	Level       string    `json:"level"`
}

var (
	errMu     sync.Mutex
	errLog    []appError
	maxErrors = 200
)

func recordError(function, message, level string) {
	errMu.Lock()
	defer errMu.Unlock()
	errLog = append(errLog, appError{
		Timestamp:   time.Now(),
		GoroutineID: goroutineID(),
		Function:    function,
		Message:     message,
		Level:       level,
	})
	if len(errLog) > maxErrors {
		errLog = errLog[len(errLog)-maxErrors:]
	}
}

// fetchAndClearErrors returns errors since last call.
func fetchAndClearErrors() []appError {
	errMu.Lock()
	defer errMu.Unlock()
	out := make([]appError, len(errLog))
	copy(out, errLog)
	errLog = errLog[:0]
	return out
}

func goroutineID() int {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	var id int
	fmt.Sscanf(string(buf[:n]), "goroutine %d ", &id)
	return id
}

var errorMessages = []string{
	"connection timeout: upstream service unreachable",
	"failed to parse JSON response: unexpected EOF",
	"database query timeout after 5s",
	"redis SET failed: READONLY",
	"HTTP 503 from payment-service",
	"file descriptor limit reached",
	"TLS handshake failed: certificate expired",
	"message queue publish failed: channel closed",
	"cache miss ratio exceeded threshold (>90%)",
	"request body too large: 15MB > 10MB limit",
	"goroutine leak detected: pool size exceeded",
	"DNS resolution failed for api.example.com",
	"rate limit exceeded: 429 Too Many Requests",
	"deadlock detected in transaction handler",
	"out of memory: cannot allocate 256MB buffer",
}

func main() {
	pid := os.Getpid()
	fmt.Printf("Target app started\n")
	fmt.Printf("  PID:       %d\n", pid)
	fmt.Printf("  pprof URL: http://localhost:6060\n")
	fmt.Printf("  GOMAXPROCS: %d\n", runtime.GOMAXPROCS(0))
	fmt.Printf("\nTo monitor this process, run:\n")
	fmt.Printf("  go run main.go -pid %d -pprof http://localhost:6060\n\n", pid)

	// Error endpoint
	http.HandleFunc("/debug/errors", func(w http.ResponseWriter, r *http.Request) {
		errs := fetchAndClearErrors()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(errs)
	})

	// Start pprof HTTP server
	go func() {
		if err := http.ListenAndServe(":6060", nil); err != nil {
			fmt.Fprintf(os.Stderr, "pprof server error: %v\n", err)
		}
	}()

	// --- Spawner: continuously manages goroutine lifecycles ---
	// Each spawner creates goroutines that live for 10-100 seconds, then die and respawn.

	work := make(chan int, 20)
	var mu sync.Mutex
	var condMu sync.Mutex
	cond := sync.NewCond(&condMu)

	// Feeders (permanent - keep channels fed)
	for i := 0; i < 3; i++ {
		go func() {
			for j := 0; ; j++ {
				work <- j
				time.Sleep(time.Duration(100+rand.Intn(300)) * time.Millisecond)
			}
		}()
	}

	// Cond broadcaster (permanent)
	go func() {
		for {
			time.Sleep(500 * time.Millisecond)
			cond.Broadcast()
		}
	}()

	// Spawner for channel workers (chan receive)
	go spawner("worker", 35, func(id int) {
		ttl := time.After(randTTL())
		for {
			select {
			case val := <-work:
				burn(time.Duration(50+rand.Intn(200)) * time.Millisecond)
				if rand.Intn(1000) == 0 {
					msg := errorMessages[rand.Intn(len(errorMessages))]
					level := "error"
					if rand.Intn(3) == 0 {
						level = "warn"
					}
					recordError(fmt.Sprintf("worker-%d", id), msg, level)
				}
				_ = val
			case <-ttl:
				return
			}
		}
	})

	// Spawner for tickers (select)
	go spawner("ticker", 15, func(id int) {
		t := time.NewTicker(time.Duration(500+rand.Intn(2000)) * time.Millisecond)
		defer t.Stop()
		deadline := time.After(randTTL())
		for {
			select {
			case <-t.C:
				burn(time.Duration(10+rand.Intn(50)) * time.Millisecond)
				if rand.Intn(1000) == 0 {
					msg := errorMessages[rand.Intn(len(errorMessages))]
					recordError(fmt.Sprintf("ticker-%d", id), msg, "error")
				}
			case <-deadline:
				return
			}
		}
	})

	// Spawner for CPU burners (running/runnable)
	go spawner("cpuBurn", 2, func(id int) {
		deadline := time.After(randTTL())
		x := 1.0
		for {
			select {
			case <-deadline:
				return
			default:
				for i := 0; i < 100_000; i++ {
					x = math.Sin(x)*math.Cos(x) + float64(id)*0.0001
				}
				runtime.Gosched()
				time.Sleep(1 * time.Millisecond)
			}
		}
	})

	// Spawner for mutex contention (semacquire)
	go spawner("mutex", 10, func(id int) {
		deadline := time.After(randTTL())
		for {
			select {
			case <-deadline:
				return
			default:
				mu.Lock()
				burn(5 * time.Millisecond)
				mu.Unlock()
				time.Sleep(time.Duration(10+rand.Intn(30)) * time.Millisecond)
			}
		}
	})

	// Spawner for IO wait (net listeners)
	var portCounter int32 = 19000
	go spawner("io-wait", 10, func(id int) {
		port := int(atomic.AddInt32(&portCounter, 1))
		addr := fmt.Sprintf("127.0.0.1:%d", port)
		ctx, cancel := context.WithTimeout(context.Background(), randTTL())
		defer cancel()
		ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
		if err != nil {
			return
		}
		defer ln.Close()
		go func() {
			<-ctx.Done()
			ln.Close()
		}()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	})

	// Spawner for sleepers (sleep)
	go spawner("sleeper", 20, func(id int) {
		deadline := time.After(randTTL())
		for {
			select {
			case <-deadline:
				return
			default:
				time.Sleep(time.Duration(1+rand.Intn(5)) * time.Second)
				burn(time.Duration(10+rand.Intn(50)) * time.Millisecond)
			}
		}
	})

	// Spawner for cond waiters (sync.Cond.Wait)
	go spawner("cond-wait", 10, func(id int) {
		deadline := time.After(randTTL())
		condMu.Lock()
		for {
			select {
			case <-deadline:
				condMu.Unlock()
				return
			default:
				cond.Wait()
				burn(1 * time.Millisecond)
			}
		}
	})

	// Spawner for ping-pong pairs (chan send/recv)
	go spawner("pingpong", 10, func(id int) {
		ch1 := make(chan int, 1)
		ch2 := make(chan int, 1)
		done := make(chan struct{})
		go func() {
			defer close(done)
			for v := range ch1 {
				burn(5 * time.Millisecond)
				select {
				case ch2 <- v + 1:
				case <-done:
					return
				}
			}
		}()
		ch1 <- 0
		deadline := time.After(randTTL())
		for {
			select {
			case v := <-ch2:
				burn(5 * time.Millisecond)
				ch1 <- v + 1
			case <-deadline:
				close(ch1)
				return
			}
		}
	})

	time.Sleep(1 * time.Second)
	fmt.Printf("Spawned ~%d goroutines\n", runtime.NumGoroutine())

	// Block forever
	select {}
}

// randTTL returns a random duration between 10 and 100 seconds.
func randTTL() time.Duration {
	return time.Duration(10+rand.Intn(91)) * time.Second
}

// spawner continuously maintains `count` goroutines. When one dies, it respawns.
func spawner(name string, count int, fn func(id int)) {
	sem := make(chan struct{}, count)
	id := 0
	for {
		sem <- struct{}{} // block if already at capacity
		go func(myID int) {
			defer func() { <-sem }()
			fn(myID)
		}(id)
		id++
		time.Sleep(100 * time.Millisecond) // stagger spawns slightly
	}
}

// burn does CPU work for approximately the given duration.
func burn(d time.Duration) {
	start := time.Now()
	x := 1.0
	for time.Since(start) < d {
		for i := 0; i < 1000; i++ {
			x = math.Sin(x) + math.Cos(x)
		}
	}
	_ = x
}
