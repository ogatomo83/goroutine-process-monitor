package collector

import (
	"context"
	"log"
	"sync"
	"time"

	"websocket-test/model"
)

// Collector periodically polls a target Go process and distributes snapshots.
type Collector struct {
	pid       int
	pprofBase string
	interval  time.Duration

	mu          sync.RWMutex
	subscribers map[chan model.Snapshot]struct{}
}

// New creates a new Collector for the given target PID and pprof base URL.
func New(pid int, pprofBase string, interval time.Duration) *Collector {
	return &Collector{
		pid:         pid,
		pprofBase:   pprofBase,
		interval:    interval,
		subscribers: make(map[chan model.Snapshot]struct{}),
	}
}

// Subscribe returns a channel that will receive snapshots.
// The caller should call Unsubscribe when done.
func (c *Collector) Subscribe() chan model.Snapshot {
	ch := make(chan model.Snapshot, 1)
	c.mu.Lock()
	c.subscribers[ch] = struct{}{}
	c.mu.Unlock()
	return ch
}

// Unsubscribe removes a subscriber channel.
func (c *Collector) Unsubscribe(ch chan model.Snapshot) {
	c.mu.Lock()
	delete(c.subscribers, ch)
	c.mu.Unlock()
	close(ch)
}

// Run starts the periodic collection loop. It blocks until ctx is cancelled.
func (c *Collector) Run(ctx context.Context) {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()

	// Collect immediately on start
	c.collectAndBroadcast()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.collectAndBroadcast()
		}
	}
}

func (c *Collector) collectAndBroadcast() {
	snap := c.collect()
	c.broadcast(snap)
}

func (c *Collector) collect() model.Snapshot {
	snap := model.Snapshot{
		Timestamp: time.Now(),
		TargetPID: c.pid,
	}

	type result struct {
		which    string
		err      error
		pi       model.ProcessInfo
		ths      []model.OSThread
		grs      []model.Goroutine
		appErrs  []model.AppError
	}

	results := make(chan result, 4)

	// Fetch process info
	go func() {
		pi, err := FetchProcessInfo(c.pid)
		results <- result{which: "process", err: err, pi: pi}
	}()

	// Fetch OS threads
	go func() {
		ths, err := FetchOSThreads(c.pid)
		results <- result{which: "threads", err: err, ths: ths}
	}()

	// Fetch goroutines
	go func() {
		grs, err := FetchGoroutines(c.pprofBase)
		results <- result{which: "goroutines", err: err, grs: grs}
	}()

	// Fetch app errors
	go func() {
		appErrs, err := FetchAppErrors(c.pprofBase)
		results <- result{which: "appErrors", err: err, appErrs: appErrs}
	}()

	var errs []string
	for i := 0; i < 4; i++ {
		r := <-results
		if r.err != nil {
			log.Printf("[collector] %s error: %v", r.which, r.err)
			errs = append(errs, r.err.Error())
		}
		switch r.which {
		case "process":
			snap.Process = r.pi
		case "threads":
			snap.OSThreads = r.ths
		case "goroutines":
			snap.Goroutines = r.grs
		case "appErrors":
			snap.AppErrors = r.appErrs
		}
	}

	if len(errs) > 0 {
		snap.Error = errs[0]
		if len(errs) > 1 {
			for _, e := range errs[1:] {
				snap.Error += "; " + e
			}
		}
	}

	return snap
}

func (c *Collector) broadcast(snap model.Snapshot) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for ch := range c.subscribers {
		select {
		case ch <- snap:
		default:
			// Drop if subscriber is slow
		}
	}
}
