package collector

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"websocket-test/model"
)

// FetchProcessInfo retrieves process-level statistics using ps.
func FetchProcessInfo(pid int) (model.ProcessInfo, error) {
	pidStr := strconv.Itoa(pid)
	out, err := exec.Command(
		"ps", "-o", "pid=,nlwp=,rss=,vsz=,%cpu=,%mem=,command=",
		"-p", pidStr,
	).Output()
	if err != nil {
		// macOS doesn't support nlwp; fall back to a simpler format
		return fetchProcessInfoMacOS(pid)
	}
	line := strings.TrimSpace(string(out))
	if line == "" {
		return model.ProcessInfo{}, fmt.Errorf("process %d not found", pid)
	}
	return parseProcessLine(line)
}

// fetchProcessInfoMacOS uses macOS-compatible ps flags.
func fetchProcessInfoMacOS(pid int) (model.ProcessInfo, error) {
	pidStr := strconv.Itoa(pid)

	// Get basic process info
	out, err := exec.Command(
		"ps", "-o", "pid=,rss=,vsz=,%cpu=,%mem=,command=",
		"-p", pidStr,
	).Output()
	if err != nil {
		return model.ProcessInfo{}, fmt.Errorf("ps process info: %w", err)
	}
	line := strings.TrimSpace(string(out))
	if line == "" {
		return model.ProcessInfo{}, fmt.Errorf("process %d not found", pid)
	}

	fields := strings.Fields(line)
	if len(fields) < 5 {
		return model.ProcessInfo{}, fmt.Errorf("unexpected ps output: %q", line)
	}

	info := model.ProcessInfo{}
	info.PID, _ = strconv.Atoi(fields[0])
	info.RSS, _ = strconv.ParseInt(fields[1], 10, 64)
	info.RSS *= 1024 // ps reports RSS in KB
	info.VSZ, _ = strconv.ParseInt(fields[2], 10, 64)
	info.VSZ *= 1024
	info.CPUPercent, _ = strconv.ParseFloat(fields[3], 64)
	info.MemPercent, _ = strconv.ParseFloat(fields[4], 64)
	info.Command = strings.Join(fields[5:], " ")

	// Get thread count from ps -M
	threadOut, err := exec.Command("ps", "-M", "-p", pidStr).Output()
	if err == nil {
		lines := strings.Split(strings.TrimSpace(string(threadOut)), "\n")
		if len(lines) > 1 {
			info.ThreadCount = len(lines) - 1 // subtract header
		}
	}

	return info, nil
}

func parseProcessLine(line string) (model.ProcessInfo, error) {
	fields := strings.Fields(line)
	if len(fields) < 6 {
		return model.ProcessInfo{}, fmt.Errorf("unexpected ps output: %q", line)
	}

	info := model.ProcessInfo{}
	info.PID, _ = strconv.Atoi(fields[0])
	info.ThreadCount, _ = strconv.Atoi(fields[1])
	info.RSS, _ = strconv.ParseInt(fields[2], 10, 64)
	info.RSS *= 1024
	info.VSZ, _ = strconv.ParseInt(fields[3], 10, 64)
	info.VSZ *= 1024
	info.CPUPercent, _ = strconv.ParseFloat(fields[4], 64)
	info.MemPercent, _ = strconv.ParseFloat(fields[5], 64)
	if len(fields) > 6 {
		info.Command = strings.Join(fields[6:], " ")
	}
	return info, nil
}
