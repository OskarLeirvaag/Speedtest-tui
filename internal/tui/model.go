package tui

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/raknoel/speedtest-tui/internal/domain"
	"github.com/raknoel/speedtest-tui/internal/provider"
)

type phase string

const (
	phaseConfig  phase = "config"
	phaseRunning phase = "running"
	phaseDone    phase = "done"
)

type nextEventMsg struct {
	event domain.Event
	ok    bool
}

type tickMsg time.Time

type startRunMsg struct {
	stream <-chan domain.Event
	err    error
	cancel context.CancelFunc
}

type durationPreset struct {
	Label   string
	Timeout time.Duration
}

var durationPresets = []durationPreset{
	{Label: "15s burst", Timeout: 15 * time.Second},
	{Label: "30s standard", Timeout: 30 * time.Second},
	{Label: "45s deep", Timeout: 45 * time.Second},
	{Label: "60s soak", Timeout: 60 * time.Second},
}

type Model struct {
	provider provider.Provider
	width    int
	height   int

	phase           phase
	selectedPreset  int
	stage           domain.Stage
	statusLine      string
	download        []float64
	upload          []float64
	latency         time.Duration
	diagnostics     map[string]string
	result          *domain.RunResult
	err             error
	stream          <-chan domain.Event
	cancel          context.CancelFunc
	lastStartedWith durationPreset
	printOnExit     bool
}

func NewModel(p provider.Provider) Model {
	return Model{
		provider:       p,
		phase:          phaseConfig,
		selectedPreset: 1,
		stage:          domain.StageDiscover,
		statusLine:     "choose a test profile and press enter to start",
		diagnostics:    map[string]string{},
		download:       make([]float64, 0, 64),
		upload:         make([]float64, 0, 64),
	}
}

func (m Model) Init() tea.Cmd {
	return tickCmd()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case tea.KeyMsg:
		return m.handleKey(msg)
	case startRunMsg:
		if msg.err != nil {
			m.err = msg.err
			m.statusLine = msg.err.Error()
			m.phase = phaseDone
			return m, nil
		}
		m.cancel = msg.cancel
		m.stream = msg.stream
		m.phase = phaseRunning
		m.statusLine = "test running"
		return m, waitForEvent(m.stream)
	case nextEventMsg:
		if !msg.ok {
			m.cancel = nil
			if m.result == nil && m.err == nil {
				m.err = fmt.Errorf("provider closed event stream without a terminal event")
				m.statusLine = m.err.Error()
			}
			m.phase = phaseDone
			return m, nil
		}
		m.consumeEvent(msg.event)
		if msg.event.Kind == domain.EventCompleted || msg.event.Kind == domain.EventFailed {
			m.cancel = nil
			m.phase = phaseDone
			return m, nil
		}
		return m, waitForEvent(m.stream)
	case tickMsg:
		return m, tickCmd()
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q":
		if m.cancel != nil {
			m.cancel()
		}
		return m, tea.Quit
	case "p":
		m.printOnExit = true
		if m.cancel != nil {
			m.cancel()
		}
		return m, tea.Quit
	}

	switch m.phase {
	case phaseConfig:
		switch msg.String() {
		case "up", "k", "left", "h":
			if m.selectedPreset > 0 {
				m.selectedPreset--
			}
		case "down", "j", "right", "l":
			if m.selectedPreset < len(durationPresets)-1 {
				m.selectedPreset++
			}
		case "enter", " ":
			m.resetRunState()
			m.lastStartedWith = durationPresets[m.selectedPreset]
			m.statusLine = "bootstrapping measurement session"
			return m, startRunCmd(m.provider, durationPresets[m.selectedPreset])
		}
	case phaseRunning:
		switch msg.String() {
		case "s", "x", "esc":
			if m.cancel != nil {
				m.cancel()
				m.statusLine = "stop requested"
			}
		}
	case phaseDone:
		switch msg.String() {
		case "enter", "r":
			m.resetRunState()
			m.phase = phaseConfig
			m.statusLine = "choose a test profile and press enter to start"
		}
	}

	return m, nil
}

func (m *Model) resetRunState() {
	m.phase = phaseConfig
	m.stage = domain.StageDiscover
	m.download = m.download[:0]
	m.upload = m.upload[:0]
	m.latency = 0
	m.diagnostics = map[string]string{}
	m.result = nil
	m.err = nil
	m.stream = nil
	m.cancel = nil
}

func (m *Model) consumeEvent(event domain.Event) {
	if event.Message != "" {
		m.statusLine = event.Message
	}
	if event.Sample != nil {
		switch event.Sample.Stage {
		case domain.StageDownload:
			m.download = appendMetric(m.download, event.Sample.Mbps)
		case domain.StageUpload:
			m.upload = appendMetric(m.upload, event.Sample.Mbps)
		}
		if event.Sample.RTT > 0 {
			m.latency = event.Sample.RTT
		}
	}
	if event.Result != nil {
		copyDiagnostics(m.diagnostics, event.Result.Diagnostics)
		m.result = event.Result
		if event.Result.Latency > 0 {
			m.latency = event.Result.Latency
		}
	}
	if event.Stage != "" {
		m.stage = event.Stage
	}
	if event.Kind == domain.EventFailed {
		if event.Err != nil {
			m.err = event.Err
			m.statusLine = event.Err.Error()
		}
		if m.result == nil && event.Result != nil {
			m.result = event.Result
		}
	}
}

func (m Model) View() string {
	theme := newTheme(true)
	if m.width < 72 || m.height < 18 {
		return theme.doc.Render(m.compactView())
	}
	return theme.doc.Render(m.fullView())
}

func (m Model) compactView() string {
	switch m.phase {
	case phaseConfig:
		lines := []string{
			"╭ speedtest-tui // neon control ╮",
			"",
			"select duration:",
		}
		for index, preset := range durationPresets {
			cursor := "○"
			if index == m.selectedPreset {
				cursor = "▶"
			}
			lines = append(lines, fmt.Sprintf("%s %s", cursor, preset.Label))
		}
		lines = append(lines, "", "⏎ start  │  p print  │  q quit")
		return strings.Join(lines, "\n")
	case phaseRunning:
		lines := []string{
			"╭ speedtest-tui // live test ╮",
			"",
			fmt.Sprintf("profile  │ %s", m.lastStartedWith.Label),
			fmt.Sprintf("stage    │ %s", m.stage),
			fmt.Sprintf("download │ %s", domain.FormatMbps(lastValue(m.download))),
			fmt.Sprintf("upload   │ %s", domain.FormatMbps(lastValue(m.upload))),
			fmt.Sprintf("latency  │ %s", domain.FormatLatency(m.latency)),
			"",
			m.statusLine,
			"",
			"s stop  │  p print  │  q quit",
		}
		return strings.Join(lines, "\n")
	default:
		lines := []string{
			"╭ speedtest-tui // summary ╮",
			"",
			fmt.Sprintf("profile  │ %s", m.lastStartedWith.Label),
			fmt.Sprintf("download │ %s", domain.FormatMbps(summaryValue(m.result, lastValue(m.download), true))),
			fmt.Sprintf("upload   │ %s", domain.FormatMbps(summaryValue(m.result, lastValue(m.upload), false))),
			fmt.Sprintf("latency  │ %s", domain.FormatLatency(summaryLatency(m.result, m.latency))),
			"",
			m.statusLine,
			"",
			"⏎ rerun  │  p print  │  q quit",
		}
		if m.err != nil {
			lines = append(lines, "error │ "+m.err.Error())
		}
		return strings.Join(lines, "\n")
	}
}

func (m Model) fullView() string {
	theme := newTheme(true)
	contentWidth := max(68, m.width-4)
	configWidth := min(84, contentWidth)
	header := lipgloss.JoinHorizontal(
		lipgloss.Top,
		theme.headerBox.Render("⚡ speedtest-tui"),
		theme.headerMeta.Render("M-Lab NDT7 // neon relay"),
	)

	background := theme.background.Width(contentWidth).Render(scanlineBackdrop(max(1, contentWidth-1), 2, trafficIntensity(m.download, m.upload)))

	switch m.phase {
	case phaseConfig:
		return lipgloss.JoinVertical(
			lipgloss.Left,
			header,
			background,
			theme.panelWide.Width(configWidth).Render(m.renderConfigPanel()),
			theme.footer.Width(configWidth).Render("↑↓ choose  │  ⏎ start  │  p print  │  q quit"),
		)
	case phaseRunning:
		graphWidth := contentWidth
		return lipgloss.JoinVertical(
			lipgloss.Left,
			header,
			"",
			theme.graphPanel.Width(graphWidth).Render(renderTrafficPanel(m.download, m.upload, graphWidth-2)),
			m.renderMetricRow(theme, contentWidth, false),
			theme.detailPanel.Width(contentWidth).Render(m.renderDiagnosticsPanel()),
			theme.footer.Width(contentWidth).Render("s stop  │  p print  │  q quit"),
		)
	default:
		graphWidth := contentWidth
		return lipgloss.JoinVertical(
			lipgloss.Left,
			header,
			"",
			theme.graphPanel.Width(graphWidth).Render(renderTrafficPanel(m.download, m.upload, graphWidth-2)),
			m.renderMetricRow(theme, contentWidth, true),
			theme.detailPanel.Width(contentWidth).Render(m.renderSummaryPanel()),
			theme.footer.Width(contentWidth).Render("⏎ rerun  │  p print  │  q quit"),
		)
	}
}

func (m Model) renderMetricRow(theme theme, contentWidth int, done bool) string {
	usable := max(62, contentWidth-6)
	latencyWidth := max(18, min(22, usable/4))
	metricWidth := max(20, (usable-latencyWidth)/2)
	uploadWidth := usable - latencyWidth - metricWidth
	latencyValue := domain.FormatLatency(m.latency)
	if done {
		latencyValue = domain.FormatLatency(summaryLatency(m.result, m.latency))
	}
	return lipgloss.JoinHorizontal(
		lipgloss.Top,
		theme.downloadPanel.Width(metricWidth).MarginRight(1).Render(renderRainPanel("download", summaryValue(m.result, lastValue(m.download), true), 1000, "cyan", metricWidth-2)),
		theme.uploadPanel.Width(uploadWidth).MarginRight(1).Render(renderRainPanel("upload", summaryValue(m.result, lastValue(m.upload), false), 1000, "pink", uploadWidth-2)),
		theme.panelNarrow.Width(latencyWidth).MarginRight(0).Render(renderInfoPanel("latency", latencyValue)),
	)
}

func (m Model) renderConfigPanel() string {
	lines := []string{
		"◆ SELECT TEST PROFILE",
		"",
		"Choose how long the measurement should run before starting.",
		"",
	}
	for index, preset := range durationPresets {
		cursor := "○"
		if index == m.selectedPreset {
			cursor = "▶"
		}
		lines = append(lines, fmt.Sprintf("%s %s", cursor, preset.Label))
	}
	lines = append(lines,
		"",
		"Backend          │ "+m.providerName(),
		"Server selection │ automatic",
		"",
		"Start            │ ⏎",
	)
	return strings.Join(lines, "\n")
}

func (m Model) renderDiagnosticsPanel() string {
	entries := [][2]string{
		{"status", m.statusLine},
		{"profile", m.lastStartedWith.Label},
		{"stage", string(m.stage)},
		{"latency", domain.FormatLatency(m.latency)},
	}
	for _, key := range sortedKeys(m.diagnostics) {
		entries = append(entries, [2]string{key, m.diagnostics[key]})
	}
	if m.err != nil {
		entries = append(entries, [2]string{"error", m.err.Error()})
	}
	return renderListPanel("diagnostics", formatEntries(entries))
}

func (m Model) renderSummaryPanel() string {
	status := "completed"
	if m.err != nil {
		status = "failed"
	}

	entries := [][2]string{
		{"status", status},
		{"profile", m.lastStartedWith.Label},
		{"provider", m.providerName()},
		{"download", domain.FormatMbps(summaryValue(m.result, lastValue(m.download), true))},
		{"upload", domain.FormatMbps(summaryValue(m.result, lastValue(m.upload), false))},
		{"latency", domain.FormatLatency(summaryLatency(m.result, m.latency))},
	}
	if m.result != nil && m.result.Server.Host != "" {
		entries = append(entries, [2]string{"server", m.result.Server.Host})
	}
	for _, key := range sortedKeys(m.diagnostics) {
		entries = append(entries, [2]string{key, m.diagnostics[key]})
	}
	if m.err != nil {
		entries = append(entries, [2]string{"error", m.err.Error()})
	}
	return renderListPanel("summary", formatEntries(entries))
}

func tickCmd() tea.Cmd {
	return tea.Tick(150*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func startRunCmd(p provider.Provider, preset durationPreset) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		stream, err := p.Run(ctx, provider.Options{Timeout: preset.Timeout})
		if err != nil {
			cancel()
			return startRunMsg{err: err}
		}
		return startRunMsg{stream: stream, cancel: cancel}
	}
}

func waitForEvent(stream <-chan domain.Event) tea.Cmd {
	return func() tea.Msg {
		event, ok := <-stream
		return nextEventMsg{event: event, ok: ok}
	}
}

func appendMetric(values []float64, value float64) []float64 {
	values = append(values, value)
	if len(values) > 48 {
		values = values[len(values)-48:]
	}
	return values
}

func lastValue(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	return values[len(values)-1]
}

func summaryValue(result *domain.RunResult, fallback float64, download bool) float64 {
	if result == nil {
		return fallback
	}
	if download && result.DownloadMbps > 0 {
		return result.DownloadMbps
	}
	if !download && result.UploadMbps > 0 {
		return result.UploadMbps
	}
	return fallback
}

func summaryLatency(result *domain.RunResult, fallback time.Duration) time.Duration {
	if result != nil && result.Latency > 0 {
		return result.Latency
	}
	return fallback
}

func (m Model) currentResult() domain.RunResult {
	result := domain.RunResult{
		ProviderName: m.providerName(),
		Server: domain.Server{
			Host: m.diagnostics["server"],
		},
		DownloadMbps: summaryValue(m.result, lastValue(m.download), true),
		UploadMbps:   summaryValue(m.result, lastValue(m.upload), false),
		Latency:      summaryLatency(m.result, m.latency),
		FinishedAt:   time.Now().UTC(),
	}
	if m.result != nil {
		result = *m.result
		if result.DownloadMbps <= 0 {
			result.DownloadMbps = lastValue(m.download)
		}
		if result.UploadMbps <= 0 {
			result.UploadMbps = lastValue(m.upload)
		}
		if result.Latency <= 0 {
			result.Latency = m.latency
		}
		if result.Server.Host == "" {
			result.Server.Host = m.diagnostics["server"]
		}
	}
	return result
}

func (m Model) providerName() string {
	if m.provider != nil {
		return m.provider.Name()
	}
	if m.result != nil && m.result.ProviderName != "" {
		return m.result.ProviderName
	}
	return "M-Lab NDT7"
}

func copyDiagnostics(dst map[string]string, src map[string]string) {
	for key, value := range src {
		dst[key] = value
	}
}

func scanlineBackdrop(width, lines int, intensity float64) string {
	glyphs := []rune("░▒▓█")
	intensity = clampFloat(intensity, 0.04, 0.65)
	rows := make([]string, 0, lines)
	for i := 0; i < lines; i++ {
		cells := make([]rune, width)
		for j := 0; j < width; j++ {
			if rand.Float64() > intensity*0.18 {
				cells[j] = ' '
				continue
			}
			cells[j] = glyphs[rand.Intn(len(glyphs))]
		}
		rows = append(rows, string(cells))
	}
	return strings.Join(rows, "\n")
}

func renderTrafficPanel(download []float64, upload []float64, contentWidth int) string {
	const labelPrefix = "download │ " // 11 chars — all labels padded to match
	sparkWidth := max(8, contentWidth-len(labelPrefix))
	downloadLine := padGraph(domain.Sparkline(download, sparkWidth), sparkWidth)
	uploadLine := padGraph(invertedSparkline(upload, sparkWidth), sparkWidth)
	return lipgloss.JoinVertical(
		lipgloss.Left,
		"◆ TRAFFIC",
		fmt.Sprintf("down     │ %s", colorLine(downloadLine, lipgloss.Color("#58F6FF"))),
		fmt.Sprintf("up       │ %s", colorLine(uploadLine, lipgloss.Color("#FF4FD8"))),
		fmt.Sprintf("download │ %s", domain.FormatMbps(lastValue(download))),
		fmt.Sprintf("upload   │ %s", domain.FormatMbps(lastValue(upload))),
	)
}

func renderRainPanel(title string, value float64, maxValue float64, tone string, contentWidth int) string {
	label := "◆ " + strings.ToUpper(title)
	style := lipgloss.NewStyle()
	direction := "↓"
	switch tone {
	case "cyan":
		style = style.Foreground(lipgloss.Color("#58F6FF"))
		direction = "↓"
	case "pink":
		style = style.Foreground(lipgloss.Color("#FF4FD8"))
		direction = "↑"
	case "amber":
		style = style.Foreground(lipgloss.Color("#FFB454"))
	}

	matrixWidth := max(8, contentWidth-2) // subtract ╎ delimiters
	return lipgloss.JoinVertical(
		lipgloss.Left,
		label+" "+direction,
		style.Render(renderMatrixPanel(value, maxValue, matrixWidth, 4)),
		style.Render(fmt.Sprintf("%s / %.0f Mbps", domain.FormatMbps(value), maxValue)),
	)
}

func renderInfoPanel(title string, value string) string {
	label := "◆ " + strings.ToUpper(title)
	return lipgloss.JoinVertical(lipgloss.Left, label, value)
}

func formatEntries(entries [][2]string) []string {
	maxLen := 0
	for _, e := range entries {
		if len(e[0]) > maxLen {
			maxLen = len(e[0])
		}
	}
	lines := make([]string, len(entries))
	for i, e := range entries {
		lines[i] = fmt.Sprintf("%-*s │ %s", maxLen, e[0], e[1])
	}
	return lines
}

func renderListPanel(title string, lines []string) string {
	label := "◆ " + strings.ToUpper(title)
	return lipgloss.JoinVertical(lipgloss.Left, label, strings.Join(lines, "\n"))
}

type theme struct {
	doc           lipgloss.Style
	headerBox     lipgloss.Style
	headerMeta    lipgloss.Style
	panelWidth    lipgloss.Style
	downloadPanel lipgloss.Style
	uploadPanel   lipgloss.Style
	panelNarrow   lipgloss.Style
	panelWide     lipgloss.Style
	detailPanel   lipgloss.Style
	graphPanel    lipgloss.Style
	background    lipgloss.Style
	footer        lipgloss.Style
}

func newTheme(colored bool) theme {
	pink := lipgloss.Color("#FF4FD8")
	cyan := lipgloss.Color("#58F6FF")
	amber := lipgloss.Color("#FFB454")
	ink := lipgloss.Color("#FFEAFB")
	dim := lipgloss.Color("#5C4B74")
	bg := lipgloss.Color("#120A1A")
	if !colored {
		pink = lipgloss.Color("7")
		cyan = lipgloss.Color("7")
		amber = lipgloss.Color("7")
		ink = lipgloss.Color("7")
		dim = lipgloss.Color("8")
		bg = lipgloss.Color("0")
	}

	panel := lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(cyan).
		Foreground(ink).
		Background(bg).
		Padding(0, 1).
		MarginRight(1)

	return theme{
		doc:           lipgloss.NewStyle().Padding(1, 2).Background(bg).Foreground(ink),
		headerBox:     panel.Foreground(pink).Bold(true),
		headerMeta:    panel.BorderForeground(amber).Foreground(cyan),
		panelWidth:    panel.Width(28).Height(6),
		downloadPanel: panel.Width(28).Height(6).BorderForeground(cyan).Foreground(cyan).Bold(true),
		uploadPanel:   panel.Width(28).Height(6).BorderForeground(pink).Foreground(pink).Bold(true),
		panelNarrow:   panel.Width(22).Height(6).BorderForeground(pink),
		panelWide:     panel.BorderForeground(lipgloss.Color("#8A6FB5")),
		detailPanel:   panel.BorderForeground(lipgloss.Color("#8A6FB5")).Height(9),
		graphPanel:    panel.BorderForeground(amber).Height(5),
		background:    lipgloss.NewStyle().Foreground(lipgloss.Color("#7B6897")).PaddingLeft(1).PaddingBottom(1),
		footer:        lipgloss.NewStyle().Foreground(ink).Background(dim).Padding(0, 1).MarginTop(1),
	}
}

func colorLine(text string, color lipgloss.Color) string {
	return lipgloss.NewStyle().Foreground(color).Render(text)
}

func invertedSparkline(values []float64, width int) string {
	if width <= 0 || len(values) == 0 {
		return ""
	}
	chars := []rune(" ▔▀█")
	if len(values) > width {
		values = values[len(values)-width:]
	}
	maxValue := 0.0
	for _, v := range values {
		if v > maxValue {
			maxValue = v
		}
	}
	if maxValue <= 0 {
		return strings.Repeat(" ", len(values))
	}
	var out strings.Builder
	for _, v := range values {
		index := int(math.Round((v / maxValue) * float64(len(chars)-1)))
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

func padGraph(text string, width int) string {
	runes := []rune(text)
	if len(runes) >= width {
		return string(runes[:width])
	}
	return string(runes) + strings.Repeat(" ", width-len(runes))
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func renderMatrixPanel(value float64, maxValue float64, width int, height int) string {
	if maxValue <= 0 {
		maxValue = 1
	}
	intensity := clampFloat(value/maxValue, 0, 1)
	glyphs := []rune("░▒▓█")
	rows := make([]string, 0, height)
	for row := 0; row < height; row++ {
		var line strings.Builder
		line.WriteRune('╎')
		for col := 0; col < width; col++ {
			columnBias := clampFloat(float64(height-row)/float64(height), 0, 1)
			dropChance := intensity * (0.35 + 0.65*columnBias)
			if rand.Float64() > dropChance {
				line.WriteRune(' ')
				continue
			}
			brightness := clampFloat(intensity*(0.5+columnBias*0.7)+(rand.Float64()*0.15), 0, 1)
			line.WriteRune(selectRainGlyph(glyphs, brightness))
		}
		line.WriteRune('╎')
		rows = append(rows, line.String())
	}

	return strings.Join(rows, "\n")
}

func selectRainGlyph(glyphs []rune, brightness float64) rune {
	switch {
	case brightness > 0.85:
		return glyphs[3]
	case brightness > 0.6:
		return glyphs[2]
	case brightness > 0.3:
		return glyphs[1]
	default:
		return glyphs[0]
	}
}

func clampFloat(value, minValue, maxValue float64) float64 {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func trafficIntensity(download []float64, upload []float64) float64 {
	return clampFloat((lastValue(download)+lastValue(upload))/2000, 0, 1)
}
