package collector

import (
	"testing"
)

const samplePsMOutput = `USER       PID   TT  %CPU STAT PRI     STIME     UTIME COMMAND
user     12345   ??   0.0 S    31T   0:00.01   0:00.44 ./target
         12345         0.0 S    31T   0:00.00   0:00.02
         12345         2.3 R    31T   0:00.01   0:01.02
         12345         0.0 S    31T   0:00.00   0:00.10
`

func TestParseOSThreads(t *testing.T) {
	threads, err := ParseOSThreads(samplePsMOutput)
	if err != nil {
		t.Fatalf("ParseOSThreads failed: %v", err)
	}
	if len(threads) != 4 {
		t.Fatalf("expected 4 threads, got %d", len(threads))
	}

	// First thread (main process line)
	th0 := threads[0]
	if th0.ThreadIndex != 0 {
		t.Errorf("th0.ThreadIndex = %d, want 0", th0.ThreadIndex)
	}
	if th0.State != "S" {
		t.Errorf("th0.State = %q, want %q", th0.State, "S")
	}
	if th0.StateFull != "Sleeping" {
		t.Errorf("th0.StateFull = %q, want %q", th0.StateFull, "Sleeping")
	}
	if th0.UserTime != "0:00.44" {
		t.Errorf("th0.UserTime = %q, want %q", th0.UserTime, "0:00.44")
	}

	// Third thread (running)
	th2 := threads[2]
	if th2.State != "R" {
		t.Errorf("th2.State = %q, want %q", th2.State, "R")
	}
	if th2.CPUPercent != 2.3 {
		t.Errorf("th2.CPUPercent = %f, want 2.3", th2.CPUPercent)
	}
	if th2.UserTime != "0:01.02" {
		t.Errorf("th2.UserTime = %q, want %q", th2.UserTime, "0:01.02")
	}
}

func TestParseOSThreadsEmpty(t *testing.T) {
	threads, err := ParseOSThreads("USER PID TT %CPU STAT PRI STIME UTIME COMMAND\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(threads) != 0 {
		t.Errorf("expected 0 threads, got %d", len(threads))
	}
}

func TestExpandState(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"R", "Running"},
		{"S", "Sleeping"},
		{"S+", "Sleeping"},
		{"U", "Uninterruptible Wait"},
		{"T", "Stopped"},
		{"Z", "Zombie"},
		{"I", "Idle"},
	}
	for _, tt := range tests {
		got := expandState(tt.input)
		if got != tt.want {
			t.Errorf("expandState(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
