package collector

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"websocket-test/model"
)

// FetchOSThreads runs ps -M and parses the output for the given PID.
func FetchOSThreads(pid int) ([]model.OSThread, error) {
	out, err := exec.Command("ps", "-M", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return nil, fmt.Errorf("ps -M: %w", err)
	}
	return ParseOSThreads(string(out))
}

// ParseOSThreads parses the output of `ps -M -p <pid>`.
// macOS ps -M output looks like:
//
//	USER      PID   TT  %CPU STAT PRI     STIME     UTIME COMMAND
//	user    12345   ??   0.0 S    31T   0:00.01   0:00.44 ./target
//	        12345         0.0 S    31T   0:00.00   0:00.02
//	        12345         2.3 R    31T   0:00.01   0:01.02
func ParseOSThreads(text string) ([]model.OSThread, error) {
	lines := strings.Split(text, "\n")
	if len(lines) < 2 {
		return nil, nil
	}

	var threads []model.OSThread
	idx := 0

	for _, line := range lines[1:] { // skip header
		line = strings.TrimRight(line, "\r\n")
		if strings.TrimSpace(line) == "" {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}

		// Determine if this is the main process line or a thread line.
		// The main line has USER as the first field; thread lines start with PID.
		var cpuStr, stateStr, priStr, stimeStr, utimeStr string

		// Try to detect: if the first field looks like a number, it's likely a thread line
		// or could be the PID from the main line with USER field stripped.
		// We work from the right side for reliability.
		// The fields order in thread lines: PID TT? %CPU STAT PRI STIME UTIME
		// The fields order in main line: USER PID TT %CPU STAT PRI STIME UTIME COMMAND...

		// Heuristic: find the STAT field (one of S, R, U, T, etc.)
		statIdx := -1
		for i, f := range fields {
			if isStatField(f) && i > 0 {
				statIdx = i
				break
			}
		}

		if statIdx == -1 || statIdx < 1 || statIdx+3 >= len(fields) {
			continue
		}

		cpuStr = fields[statIdx-1]
		stateStr = fields[statIdx]
		priStr = fields[statIdx+1]
		stimeStr = fields[statIdx+2]
		utimeStr = fields[statIdx+3]

		cpu, _ := strconv.ParseFloat(cpuStr, 64)

		threads = append(threads, model.OSThread{
			ThreadIndex: idx,
			State:       stateStr,
			StateFull:   expandState(stateStr),
			Priority:    priStr,
			UserTime:    utimeStr,
			SystemTime:  stimeStr,
			CPUPercent:  cpu,
		})
		idx++
	}

	return threads, nil
}

// isStatField checks if a string looks like a macOS ps STAT field.
func isStatField(s string) bool {
	if len(s) == 0 || len(s) > 5 {
		return false
	}
	// First character should be one of: R(running), S(sleeping), U(uninterruptible),
	// T(stopped), Z(zombie), I(idle)
	switch s[0] {
	case 'R', 'S', 'U', 'T', 'Z', 'I':
		return true
	}
	return false
}

// expandState provides a human-readable description for common ps STAT codes.
func expandState(s string) string {
	if len(s) == 0 {
		return "unknown"
	}
	switch s[0] {
	case 'R':
		return "Running"
	case 'S':
		return "Sleeping"
	case 'U':
		return "Uninterruptible Wait"
	case 'T':
		return "Stopped"
	case 'Z':
		return "Zombie"
	case 'I':
		return "Idle"
	default:
		return string(s)
	}
}
