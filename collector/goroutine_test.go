package collector

import (
	"testing"
)

const samplePprofOutput = `goroutine 1 [running]:
main.main()
	/Users/foo/main.go:15 +0x1a0

goroutine 22 [chan receive, 5 minutes]:
main.worker(0x1)
	/Users/foo/worker.go:42 +0x80
created by main.main in goroutine 1

goroutine 33 [select, locked to thread]:
net/http.(*Server).Serve(0xc0001a4000)
	/usr/local/go/src/net/http/server.go:3232 +0x380
net/http.ListenAndServe(...)
	/usr/local/go/src/net/http/server.go:3481
main.startServer()
	/Users/foo/server.go:10 +0x60
created by main.main in goroutine 1

goroutine 44 [IO wait]:
internal/poll.runtime_pollWait(0x1234, 0x72)
	/usr/local/go/src/runtime/netpoll.go:345 +0x80
net.(*pollDesc).waitRead(...)
	/usr/local/go/src/net/fd_poll_runtime.go:89
net.(*netFD).Read(0xc000198000, {0xc000200000, 0x1000, 0x1000})
	/usr/local/go/src/net/fd_posix.go:55 +0x28
created by net/http.(*Server).Serve in goroutine 33
`

func TestParseGoroutines(t *testing.T) {
	gs, err := ParseGoroutines(samplePprofOutput)
	if err != nil {
		t.Fatalf("ParseGoroutines failed: %v", err)
	}
	if len(gs) != 4 {
		t.Fatalf("expected 4 goroutines, got %d", len(gs))
	}

	// goroutine 1 [running]
	g1 := gs[0]
	if g1.ID != 1 {
		t.Errorf("g1.ID = %d, want 1", g1.ID)
	}
	if g1.State != "running" {
		t.Errorf("g1.State = %q, want %q", g1.State, "running")
	}
	if g1.TopFunction != "main.main" {
		t.Errorf("g1.TopFunction = %q, want %q", g1.TopFunction, "main.main")
	}
	if len(g1.StackFrames) != 1 {
		t.Errorf("g1 stack frames = %d, want 1", len(g1.StackFrames))
	}

	// goroutine 22 [chan receive, 5 minutes]
	g22 := gs[1]
	if g22.ID != 22 {
		t.Errorf("g22.ID = %d, want 22", g22.ID)
	}
	if g22.State != "chan receive" {
		t.Errorf("g22.State = %q, want %q", g22.State, "chan receive")
	}
	if g22.WaitMinutes != 5 {
		t.Errorf("g22.WaitMinutes = %d, want 5", g22.WaitMinutes)
	}
	if g22.CreatedBy != "main.main" {
		t.Errorf("g22.CreatedBy = %q, want %q", g22.CreatedBy, "main.main")
	}

	// goroutine 33 [select, locked to thread]
	g33 := gs[2]
	if g33.ID != 33 {
		t.Errorf("g33.ID = %d, want 33", g33.ID)
	}
	if g33.State != "select" {
		t.Errorf("g33.State = %q, want %q", g33.State, "select")
	}
	if !g33.LockedToThread {
		t.Error("g33.LockedToThread should be true")
	}
	if len(g33.StackFrames) != 3 {
		t.Errorf("g33 stack frames = %d, want 3", len(g33.StackFrames))
	}
	if g33.TopFunction != "net/http.(*Server).Serve" {
		t.Errorf("g33.TopFunction = %q, want %q", g33.TopFunction, "net/http.(*Server).Serve")
	}

	// goroutine 44 [IO wait]
	g44 := gs[3]
	if g44.ID != 44 {
		t.Errorf("g44.ID = %d, want 44", g44.ID)
	}
	if g44.State != "IO wait" {
		t.Errorf("g44.State = %q, want %q", g44.State, "IO wait")
	}
	if g44.CreatedBy != "net/http.(*Server).Serve" {
		t.Errorf("g44.CreatedBy = %q, want %q", g44.CreatedBy, "net/http.(*Server).Serve")
	}
}

func TestParseGoroutineState(t *testing.T) {
	tests := []struct {
		input       string
		state       string
		waitMinutes int64
		locked      bool
	}{
		{"running", "running", 0, false},
		{"chan receive, 5 minutes", "chan receive", 5, false},
		{"select, locked to thread", "select", 0, true},
		{"chan receive, 120 minutes, locked to thread", "chan receive", 120, true},
	}
	for _, tt := range tests {
		state, wait, locked := parseGoroutineState(tt.input)
		if state != tt.state || wait != tt.waitMinutes || locked != tt.locked {
			t.Errorf("parseGoroutineState(%q) = (%q, %d, %v), want (%q, %d, %v)",
				tt.input, state, wait, locked, tt.state, tt.waitMinutes, tt.locked)
		}
	}
}

func TestParseGoroutinesEmpty(t *testing.T) {
	gs, err := ParseGoroutines("")
	if err != nil {
		t.Fatalf("ParseGoroutines empty failed: %v", err)
	}
	if len(gs) != 0 {
		t.Errorf("expected 0 goroutines, got %d", len(gs))
	}
}
