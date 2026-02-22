package model

import "time"

// Snapshot represents a single point-in-time observation of a Go process.
type Snapshot struct {
	Timestamp  time.Time   `json:"timestamp"`
	TargetPID  int         `json:"targetPid"`
	Process    ProcessInfo `json:"process"`
	OSThreads  []OSThread  `json:"osThreads"`
	Goroutines []Goroutine `json:"goroutines"`
	AppErrors  []AppError  `json:"appErrors,omitempty"`
	Error      string      `json:"error,omitempty"`
}

// ProcessInfo holds OS-level process statistics.
type ProcessInfo struct {
	PID         int     `json:"pid"`
	ThreadCount int     `json:"threadCount"`
	RSS         int64   `json:"rss"`
	VSZ         int64   `json:"vsz"`
	CPUPercent  float64 `json:"cpuPercent"`
	MemPercent  float64 `json:"memPercent"`
	Command     string  `json:"command"`
}

// OSThread represents a single OS-level thread from ps -M output.
type OSThread struct {
	ThreadIndex int     `json:"threadIndex"`
	State       string  `json:"state"`
	StateFull   string  `json:"stateFull"`
	Priority    string  `json:"priority"`
	UserTime    string  `json:"userTime"`
	SystemTime  string  `json:"systemTime"`
	CPUPercent  float64 `json:"cpuPercent"`
}

// Goroutine represents a single goroutine parsed from pprof debug=2.
type Goroutine struct {
	ID             int     `json:"id"`
	State          string  `json:"state"`
	WaitMinutes    int64   `json:"waitMinutes"`
	LockedToThread bool    `json:"lockedToThread"`
	TopFunction    string  `json:"topFunction"`
	CreatedBy      string  `json:"createdBy"`
	StackFrames    []Frame `json:"stackFrames"`
}

// Frame represents a single stack frame in a goroutine's call stack.
type Frame struct {
	Function string `json:"function"`
	File     string `json:"file"`
	Line     int    `json:"line"`
}

// AppError represents an application-level error from the target process.
type AppError struct {
	Timestamp   time.Time `json:"timestamp"`
	GoroutineID int       `json:"goroutineId"`
	Function    string    `json:"function"`
	Message     string    `json:"message"`
	Level       string    `json:"level"`
}
