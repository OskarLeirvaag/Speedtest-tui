package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/raknoel/speedtest-tui/internal/domain"
	"github.com/raknoel/speedtest-tui/internal/provider"
)

func Run(p provider.Provider) (domain.RunResult, error, bool) {
	model := NewModel(p)
	finalModel, err := tea.NewProgram(model, tea.WithAltScreen()).Run()
	if err != nil {
		return domain.RunResult{}, err, false
	}

	out := finalModel.(Model)
	if out.result != nil {
		return *out.result, out.err, out.printOnExit
	}
	if out.printOnExit {
		return out.currentResult(), out.err, true
	}
	return domain.RunResult{}, out.err, false
}

func Snapshot(state string, width, height int) string {
	model := NewModel(nil)
	model.width = width
	model.height = height
	model.selectedPreset = 2
	model.lastStartedWith = durationPresets[1]
	model.stage = domain.StageUpload
	model.statusLine = "stream locked // refining layout"
	model.download = []float64{40, 100, 180, 320, 450, 540, 610, 700, 760, 810, 840}
	model.upload = []float64{12, 40, 60, 90, 120, 180, 240, 310, 350, 390, 430}
	model.latency = 14 * time.Millisecond
	model.diagnostics = map[string]string{
		"backend": "M-Lab NDT7",
		"server":  "mlab.example.net",
	}
	model.result = &domain.RunResult{
		ProviderName: "M-Lab NDT7",
		Server: domain.Server{
			Host: "mlab.example.net",
		},
		DownloadMbps: 842,
		UploadMbps:   431,
		Latency:      14 * time.Millisecond,
	}

	switch strings.ToLower(state) {
	case "config":
		model.phase = phaseConfig
		model.statusLine = "choose a test profile and press enter to start"
	case "summary", "done":
		model.phase = phaseDone
		model.statusLine = "measurement complete"
	default:
		model.phase = phaseRunning
	}

	theme := newTheme(false)
	if width < 72 || height < 18 {
		return theme.doc.Render(model.compactView())
	}

	return theme.doc.Render(model.fullView())
}

func SnapshotHelp() string {
	return fmt.Sprintln("snapshot  render a plain UTF-8 TUI frame; optional states: config, running, summary")
}
