package domain

import (
	"fmt"
	"math"
	"strings"
	"time"
)

type EventKind string

const (
	EventInfo      EventKind = "info"
	EventStage     EventKind = "stage"
	EventSample    EventKind = "sample"
	EventCompleted EventKind = "completed"
	EventFailed    EventKind = "failed"
)

type Stage string

const (
	StageDiscover    Stage = "discover"
	StageLatency     Stage = "latency"
	StageDownload    Stage = "download"
	StageUpload      Stage = "upload"
	StageDiagnostics Stage = "diagnostics"
	StageComplete    Stage = "complete"
)

type RunStatus string

const (
	StatusRunning RunStatus = "running"
	StatusOK      RunStatus = "ok"
	StatusFailed  RunStatus = "failed"
)

type Server struct {
	ID       string
	Name     string
	Location string
	Host     string
}

type Sample struct {
	Stage     Stage
	At        time.Time
	Elapsed   time.Duration
	Mbps      float64
	RTT       time.Duration
	Direction string
}

type RunResult struct {
	ID               string
	ProviderID       string
	ProviderName     string
	Server           Server
	StartedAt        time.Time
	FinishedAt       time.Time
	Status           RunStatus
	Error            string
	DownloadMbps     float64
	UploadMbps       float64
	Latency          time.Duration
	Diagnostics      map[string]string
	Samples          []Sample
	SupportsDownload bool
	SupportsUpload   bool
}

type Event struct {
	Kind    EventKind
	Stage   Stage
	At      time.Time
	Message string
	Sample  *Sample
	Result  *RunResult
	Err     error
}

func FormatMbps(value float64) string {
	if value <= 0 {
		return "--"
	}
	if value >= 1000 {
		return fmt.Sprintf("%.2f Gbps", value/1000)
	}
	return fmt.Sprintf("%.2f Mbps", value)
}

func FormatLatency(value time.Duration) string {
	if value <= 0 {
		return "--"
	}
	if value < time.Millisecond {
		return value.Round(time.Microsecond).String()
	}
	return value.Round(time.Millisecond).String()
}

func FormatPercent(done, total int) string {
	if total <= 0 {
		return "--"
	}
	return fmt.Sprintf("%d%%", int(math.Round(float64(done)/float64(total)*100)))
}

func Sparkline(values []float64, width int) string {
	if width <= 0 || len(values) == 0 {
		return ""
	}

	chars := []rune("▁▂▃▄▅▆▇█")
	if len(values) > width {
		values = values[len(values)-width:]
	}

	maxValue := 0.0
	for _, value := range values {
		if value > maxValue {
			maxValue = value
		}
	}
	if maxValue <= 0 {
		return strings.Repeat(string(chars[0]), len(values))
	}

	var out strings.Builder
	for _, value := range values {
		index := int(math.Round((value / maxValue) * float64(len(chars)-1)))
		if index < 0 {
			index = 0
		}
		if index >= len(chars) {
			index = len(chars) - 1
		}
		out.WriteRune(chars[index])
	}
	return out.String()
}
