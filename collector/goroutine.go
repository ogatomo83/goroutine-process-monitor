package collector

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"websocket-test/model"
)

var (
	// goroutine 1 [running]:
	// goroutine 22 [chan receive, 5 minutes]:
	// goroutine 33 [select, locked to thread]:
	reGoroutineHeader = regexp.MustCompile(
		`^goroutine (\d+) \[([^\]]+)\]:$`,
	)
	// main.worker(0x1, 0x2)
	reFuncCall = regexp.MustCompile(
		`^(\S+)\(.*\)$`,
	)
	// 	/Users/foo/main.go:42 +0x1a
	reFileLine = regexp.MustCompile(
		`^\t(.+):(\d+)`,
	)
	// created by main.main in goroutine 1
	// created by main.main
	reCreatedBy = regexp.MustCompile(
		`^created by (.+?)(?:\s+in goroutine \d+)?$`,
	)
)

// FetchGoroutines retrieves and parses goroutine info from a pprof endpoint.
func FetchGoroutines(pprofBase string) ([]model.Goroutine, error) {
	url := strings.TrimRight(pprofBase, "/") + "/debug/pprof/goroutine?debug=2"
	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetch goroutines: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch goroutines: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read goroutine body: %w", err)
	}
	return ParseGoroutines(string(body))
}

// ParseGoroutines parses the text output of /debug/pprof/goroutine?debug=2.
func ParseGoroutines(text string) ([]model.Goroutine, error) {
	var goroutines []model.Goroutine
	lines := strings.Split(text, "\n")

	var cur *model.Goroutine
	var pendingFunc string

	for _, line := range lines {
		// Check for goroutine header
		if m := reGoroutineHeader.FindStringSubmatch(line); m != nil {
			// Save previous goroutine
			if cur != nil {
				goroutines = append(goroutines, *cur)
			}
			id, _ := strconv.Atoi(m[1])
			state, wait, locked := parseGoroutineState(m[2])
			cur = &model.Goroutine{
				ID:             id,
				State:          state,
				WaitMinutes:    wait,
				LockedToThread: locked,
			}
			pendingFunc = ""
			continue
		}

		if cur == nil {
			continue
		}

		// Check for "created by" line
		if m := reCreatedBy.FindStringSubmatch(line); m != nil {
			cur.CreatedBy = m[1]
			pendingFunc = ""
			continue
		}

		// Check for function call line
		if m := reFuncCall.FindStringSubmatch(line); m != nil {
			pendingFunc = m[1]
			continue
		}

		// Check for file:line
		if m := reFileLine.FindStringSubmatch(line); m != nil && pendingFunc != "" {
			lineNum, _ := strconv.Atoi(m[2])
			frame := model.Frame{
				Function: pendingFunc,
				File:     m[1],
				Line:     lineNum,
			}
			cur.StackFrames = append(cur.StackFrames, frame)
			if cur.TopFunction == "" {
				cur.TopFunction = pendingFunc
			}
			pendingFunc = ""
			continue
		}

		// Empty line signals end of a goroutine block
		if strings.TrimSpace(line) == "" && cur != nil {
			goroutines = append(goroutines, *cur)
			cur = nil
			pendingFunc = ""
		}
	}

	// Don't forget the last goroutine if no trailing newline
	if cur != nil {
		goroutines = append(goroutines, *cur)
	}

	return goroutines, nil
}

// parseGoroutineState parses the state string inside brackets.
// Examples: "running", "chan receive, 5 minutes", "select, locked to thread"
func parseGoroutineState(raw string) (state string, waitMinutes int64, locked bool) {
	parts := strings.Split(raw, ", ")
	state = parts[0]
	for _, p := range parts[1:] {
		if p == "locked to thread" {
			locked = true
			continue
		}
		// Try to parse wait duration like "5 minutes" or "120 minutes"
		if strings.HasSuffix(p, " minutes") {
			numStr := strings.TrimSuffix(p, " minutes")
			if n, err := strconv.ParseInt(numStr, 10, 64); err == nil {
				waitMinutes = n
			}
		}
	}
	return
}
