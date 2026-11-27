package ui

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/4everdies/augustuslauncher/internal/pipeline"
)

var (
	colViolet = lipgloss.Color("#A78BFA")
	colCyan   = lipgloss.Color("#22D3EE")
	colGreen  = lipgloss.Color("#34D399")
	colRed    = lipgloss.Color("#F87171")
	colMuted  = lipgloss.Color("#6B7280")
	colDim    = lipgloss.Color("#4B5563")
	colWhite  = lipgloss.Color("#F9FAFB")

	styleTitle  = lipgloss.NewStyle().Foreground(colWhite).Bold(true)
	styleAccent = lipgloss.NewStyle().Foreground(colViolet).Bold(true)
	styleCyan   = lipgloss.NewStyle().Foreground(colCyan).Bold(true)
	styleMuted  = lipgloss.NewStyle().Foreground(colMuted)
	styleGreen  = lipgloss.NewStyle().Foreground(colGreen)
	styleRed    = lipgloss.NewStyle().Foreground(colRed)
	styleDim    = lipgloss.NewStyle().Foreground(colDim)
	styleBox    = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colViolet).
			Padding(0, 2)
)

const bannerASCII = "     _   _\n" +
	"    (_>o<_)\n" +
	"    /\\___/\\       .----------.\n" +
	"   /       \\     <  augustus  )\n" +
	"  (  ^   ^  )     `----------'\n" +
	"==(    w    )==\n" +
	"   \\_______/\n" +
	"   /       \\\n" +
	"  /  |   |  \\    .-.\n" +
	" (   |   |   )  /   '\n" +
	"  \\_(_)_(_)_/__/"

type phase int

const (
	phaseSplash phase = iota
	phaseInstall
	phaseDone
	phaseError
)

type stepStatus int

const (
	statusPending stepStatus = iota
	statusRunning
	statusDone
	statusSkipped
	statusFailed
)

type stepState struct {
	title  string
	status stepStatus
	detail string
}

type Model struct {
	ctx    context.Context
	cancel context.CancelFunc
	pipe   *pipeline.Pipeline

	phase  phase
	width  int
	height int
	blink  bool
	spin   int

	ch      chan pipeline.Event
	steps   []stepState
	cur     int64
	total   int64
	logLine string
	err     error
	result  pipeline.Result

	bar progress.Model
}

func newModel(ctx context.Context, pipe *pipeline.Pipeline) *Model {
	child, cancel := context.WithCancel(ctx)
	m := &Model{
		ctx:    child,
		cancel: cancel,
		pipe:   pipe,
		width:  100,
		height: 30,
		steps: []stepState{
			{title: "Java 8 runtime"},
			{title: "Visual C++ runtime"},
			{title: "OpenAugustus client"},
			{title: "Launch"},
		},
		bar: progress.New(progress.WithGradient("#A78BFA", "#22D3EE")),
	}
	if runtime.GOOS != "windows" {
		m.steps[pipeline.StepVCRedist].status = statusSkipped
		m.steps[pipeline.StepVCRedist].detail = "not required"
	}
	return m
}

func Run(ctx context.Context, pipe *pipeline.Pipeline) (pipeline.Result, error) {
	m := newModel(ctx, pipe)
	final, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if err != nil {
		return pipeline.Result{}, err
	}
	fm, ok := final.(*Model)
	if !ok {
		return pipeline.Result{}, errors.New("unexpected TUI model")
	}
	if fm.err != nil {
		return pipeline.Result{}, fm.err
	}
	return fm.result, nil
}

type (
	blinkMsg  struct{}
	spinMsg   struct{}
	launchMsg struct{}
	doneMsg   struct{}
)

func (m *Model) Init() tea.Cmd {
	return blinkCmd()
}

func blinkCmd() tea.Cmd {
	return tea.Tick(600*time.Millisecond, func(time.Time) tea.Msg { return blinkMsg{} })
}

func spinCmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return spinMsg{} })
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case blinkMsg:
		m.blink = !m.blink
		return m, blinkCmd()

	case spinMsg:
		if m.phase == phaseInstall {
			m.spin++
			return m, spinCmd()
		}
		return m, nil

	case launchMsg:
		if m.phase == phaseDone {
			return m, tea.Quit
		}
		return m, nil

	case doneMsg:
		if m.phase == phaseInstall {
			m.err = errors.New("installer stopped unexpectedly")
			m.phase = phaseError
		}
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			m.cancel()
			return m, tea.Quit
		case "enter", "r":
			switch m.phase {
			case phaseSplash:
				m.phase = phaseInstall
				return m, m.startInstall()
			case phaseError:
				m.phase = phaseInstall
				return m, m.startInstall()
			case phaseDone:
				return m, tea.Quit
			}
		}
		return m, nil

	case pipeline.Event:
		return m.handleEvent(msg)
	}
	return m, nil
}

func (m *Model) startInstall() tea.Cmd {
	m.ch = make(chan pipeline.Event, 64)
	m.cur, m.total = 0, 0
	m.logLine = ""
	m.err = nil
	m.result = pipeline.Result{}

	for i := range m.steps {
		if i == int(pipeline.StepVCRedist) && runtime.GOOS != "windows" {
			m.steps[i].status = statusSkipped
			m.steps[i].detail = "not required"
			continue
		}
		m.steps[i].status = statusPending
		m.steps[i].detail = ""
	}
	m.steps[pipeline.StepJava].status = statusRunning

	return tea.Batch(
		startWorker(m.ctx, m.pipe, m.ch),
		waitForEvent(m.ch),
		spinCmd(),
	)
}

func startWorker(ctx context.Context, p *pipeline.Pipeline, ch chan pipeline.Event) tea.Cmd {
	return func() tea.Msg {
		go func() {
			_, _ = p.Run(ctx, ch)
		}()
		return nil
	}
}

func waitForEvent(ch <-chan pipeline.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return doneMsg{}
		}
		return ev
	}
}

func (m *Model) handleEvent(ev pipeline.Event) (tea.Model, tea.Cmd) {
	switch ev.Kind {
	case pipeline.EvStepStart:
		m.cur, m.total = 0, 0
		if ev.Message != "" {
			m.logLine = ev.Message
		}
		if int(ev.Step) < len(m.steps) {
			m.steps[ev.Step].status = statusRunning
		}

	case pipeline.EvProgress:
		m.cur, m.total = ev.Cur, ev.Total

	case pipeline.EvStepDone:
		if int(ev.Step) < len(m.steps) {
			if m.steps[ev.Step].status != statusSkipped {
				m.steps[ev.Step].status = statusDone
			}
			m.steps[ev.Step].detail = ev.Message
		}
		if ev.Message != "" {
			m.logLine = ev.Message
		}

	case pipeline.EvLog:
		m.logLine = ev.Message

	case pipeline.EvFinished:
		if ev.Err != nil {
			m.err = ev.Err
			m.phase = phaseError
			if int(ev.Step) < len(m.steps) {
				m.steps[ev.Step].status = statusFailed
				m.steps[ev.Step].detail = ev.Err.Error()
			}
			return m, nil
		}
		m.result = ev.Result
		m.phase = phaseDone
		m.steps[pipeline.StepLaunch].status = statusDone
		m.steps[pipeline.StepLaunch].detail = "starting OpenAugustus"
		m.logLine = "starting OpenAugustus"
		return m, tea.Tick(1200*time.Millisecond, func(time.Time) tea.Msg { return launchMsg{} })
	}

	return m, waitForEvent(m.ch)
}

func (m *Model) View() string {
	w, h := m.width, m.height
	if w <= 0 {
		w = 100
	}
	if h <= 0 {
		h = 30
	}

	var body string
	switch m.phase {
	case phaseSplash:
		body = m.viewSplash()
	case phaseInstall, phaseDone:
		body = m.viewInstall()
	case phaseError:
		body = m.viewError()
	}
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, body)
}

func (m *Model) viewSplash() string {
	banner := bannerView(m.width)
	sub := styleMuted.Render("minecraft utility client loader")
	discord := styleBox.Render(styleCyan.Render("discord.gg/crackcrew"))
	press := styleMuted.Render("press enter to continue")
	if m.blink {
		press = styleAccent.Render("press enter to continue")
	}

	return lipgloss.JoinVertical(lipgloss.Center,
		"",
		banner,
		"",
		sub,
		"",
		discord,
		"",
		press,
	)
}

func (m *Model) viewInstall() string {
	header := lipgloss.JoinHorizontal(lipgloss.Center,
		styleAccent.Render("OPEN AUGUSTUS"),
		styleMuted.Render("  -  loader"),
	)
	rule := styleDim.Render(strings.Repeat("-", 54))

	rows := make([]string, 0, len(m.steps))
	for _, st := range m.steps {
		icon := m.icon(st.status)
		title := styleTitle.Render(pad(st.title, 24))
		detail := styleMuted.Render(st.detail)

		switch st.status {
		case statusRunning:
			title = styleAccent.Render(pad(st.title, 24))
			detail = styleCyan.Render(st.detail)
		case statusFailed:
			title = styleRed.Render(pad(st.title, 24))
			detail = styleRed.Render(st.detail)
		}
		rows = append(rows, fmt.Sprintf("  %s %s %s", icon, title, detail))
	}

	parts := []string{header, rule}
	parts = append(parts, rows...)

	if m.phase == phaseInstall && (m.total > 0 || m.cur > 0) {
		pct := 0.0
		if m.total > 0 {
			pct = float64(m.cur) / float64(m.total)
			if pct > 1 {
				pct = 1
			}
		}
		pw := m.width - 20
		if pw > 64 {
			pw = 64
		}
		if pw < 24 {
			pw = 24
		}
		m.bar.Width = pw
		stats := ""
		if m.total > 0 {
			stats = fmt.Sprintf("  %3.0f%%   %s / %s", pct*100, humanBytes(m.cur), humanBytes(m.total))
		} else {
			stats = fmt.Sprintf("  %s", humanBytes(m.cur))
		}
		parts = append(parts, "")
		parts = append(parts, "  "+m.bar.ViewAs(pct)+styleMuted.Render(stats))
	}

	if m.logLine != "" {
		parts = append(parts, "")
		parts = append(parts, styleMuted.Render("  "+truncate(m.logLine, max(20, m.width-6))))
	}

	parts = append(parts, "", styleDim.Render("discord.gg/crackcrew"))
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (m *Model) viewError() string {
	header := styleRed.Render("INSTALL FAILED")
	msg := styleTitle.Render(wrapText(m.err.Error(), max(40, m.width-24)))
	hint := styleMuted.Render("r retry    q quit")

	box := styleBox.Render(lipgloss.JoinVertical(lipgloss.Left,
		header,
		"",
		msg,
		"",
		hint,
	))
	return lipgloss.JoinVertical(lipgloss.Center,
		box,
		"",
		styleDim.Render("discord.gg/crackcrew"),
	)
}

func (m *Model) icon(s stepStatus) string {
	switch s {
	case statusDone:
		return styleGreen.Render("[ok]")
	case statusRunning:
		frames := []string{"[|] ", "[/] ", "[-] ", "[\\] "}
		return styleCyan.Render(frames[m.spin%len(frames)])
	case statusFailed:
		return styleRed.Render("[x] ")
	case statusSkipped:
		return styleMuted.Render("[--]")
	default:
		return styleMuted.Render("[  ]")
	}
}

func bannerView(width int) string {
	if width > 0 && width < 56 {
		return styleAccent.Render("OPEN AUGUSTUS")
	}
	lines := strings.Split(bannerASCII, "\n")
	maxW := 0
	for _, line := range lines {
		if w := lipgloss.Width(line); w > maxW {
			maxW = w
		}
	}
	colors := []lipgloss.Color{"#7C3AED", "#8B5CF6", "#A78BFA", "#22D3EE", "#38BDF8"}
	out := make([]string, 0, len(lines))
	for i, line := range lines {
		if pad := maxW - lipgloss.Width(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		out = append(out, lipgloss.NewStyle().Foreground(colors[i%len(colors)]).Render(line))
	}
	return strings.Join(out, "\n")
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func pad(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-len(s))
}

func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 3 {
		return string(r[:n])
	}
	return string(r[:n-3]) + "..."
}

func wrapText(s string, width int) string {
	if width < 10 {
		width = 10
	}
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		var line string
		for _, w := range words {
			if line == "" {
				line = w
				continue
			}
			if len(line)+1+len(w) <= width {
				line += " " + w
				continue
			}
			lines = append(lines, line)
			line = w
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}
