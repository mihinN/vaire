// Package ui is the Bubble Tea terminal interface. It is the only place that
// knows about both the clang and the readelf packages: it asks clang to run a
// stage and, for ELF-producing stages, hands the artifact to readelf.
package ui

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"vaire/internal/clang"
	"vaire/internal/readelf"
)

const (
	sidebarW   = 26
	minWidth   = 72
	minHeight  = 20
	numButtons = 4 // next, run all, executable, stop
)

type status int

const (
	statusIdle status = iota
	statusRunning
	statusDone
	statusFailed
)

type stageState struct {
	status status
	res    clang.Result
	err    error
	report *readelf.Report // ELF stages only
}

type stageDoneMsg struct {
	id     clang.StageID
	res    clang.Result
	err    error
	report *readelf.Report
}

type viewTab int

const (
	tabMap viewTab = iota
	tabSymbols
	tabRelocs
	tabHeader
)

var tabNames = []string{"Segment map", "Symbols", "Relocations", "ELF header"}

type focus int

const (
	focusSegments focus = iota
	focusSections
)

// Model is the root Bubble Tea model.
type Model struct {
	ctx    context.Context
	cancel context.CancelFunc
	active sync.RWMutex
	runner *clang.Runner
	states []stageState
	cur    clang.StageID // stage shown in the content pane

	auto    bool // "run all" is in progress
	ticking bool
	status  string // transient message in the help bar

	width, height int
	spin          spinner.Model
	vp            viewport.Model

	// segment <-> section map state
	tab    viewTab
	focus  focus
	selSeg int
	selSec int
	scroll int
}

// New creates the model. Init runs the first stage immediately; every later
// stage waits for the user (next / run all / jump to executable / click).
func New(r *clang.Runner) *Model {
	ctx, cancel := context.WithCancel(context.Background())
	return &Model{
		ctx: ctx, cancel: cancel,
		runner: r,
		states: make([]stageState, len(clang.Stages)),
		spin:   spinner.New(spinner.WithSpinner(spinner.MiniDot)),
		vp:     viewport.New(0, 0),
	}
}

func (m *Model) Init() tea.Cmd { return m.show(clang.Preprocess) }

// ---- commands ---------------------------------------------------------------

// Close cancels running commands and waits for them before artifact cleanup.
func (m *Model) Close() {
	m.cancel()
	m.active.Lock()
	m.active.Unlock()
}

func (m *Model) runStage(id clang.StageID) tea.Cmd {
	return func() tea.Msg {
		// Bubble Tea may dispatch queued commands after the program exits.
		m.active.RLock()
		defer m.active.RUnlock()
		if err := m.ctx.Err(); err != nil {
			return stageDoneMsg{id: id, err: err}
		}
		ctx, cancel := context.WithTimeout(m.ctx, 2*time.Minute)
		defer cancel()
		msg := stageDoneMsg{id: id}
		msg.res, msg.err = m.runner.Run(ctx, id)
		if msg.err == nil && id.IsELF() && msg.res.Artifact != "" {
			msg.report, msg.err = readelf.Analyze(ctx, msg.res.Artifact)
			if msg.report != nil {
				msg.report.Warnings = append(msg.report.Warnings, msg.res.Warnings...)
			}
		}
		return msg
	}
}

// start launches a stage if it has not run yet.
func (m *Model) start(id clang.StageID) tea.Cmd {
	st := &m.states[id]
	if st.status != statusIdle {
		return nil
	}
	st.status = statusRunning
	cmds := []tea.Cmd{m.runStage(id)}
	if !m.ticking {
		m.ticking = true
		cmds = append(cmds, m.spin.Tick)
	}
	return tea.Batch(cmds...)
}

// show makes id the visible stage and runs it if needed.
func (m *Model) show(id clang.StageID) tea.Cmd {
	m.cur = id
	m.tab = tabMap
	if id == clang.Object {
		m.tab = tabRelocs // the object file is where relocations are born
	}
	m.status = ""
	cmd := m.start(id)
	m.resetMap()
	m.refresh(true)
	return cmd
}

func (m *Model) nextIdle() (clang.StageID, bool) {
	for i, st := range m.states {
		if st.status == statusIdle {
			return clang.StageID(i), true
		}
	}
	return 0, false
}

func (m *Model) next() tea.Cmd {
	id, ok := m.nextIdle()
	if !ok {
		m.auto = false
		m.status = "every stage has already run"
		return nil
	}
	return m.show(id)
}

func (m *Model) anyRunning() bool {
	for _, st := range m.states {
		if st.status == statusRunning {
			return true
		}
	}
	return false
}

// ---- update -----------------------------------------------------------------

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.refresh(false)
		return m, nil

	case spinner.TickMsg:
		if !m.anyRunning() {
			m.ticking = false
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case stageDoneMsg:
		return m.onStageDone(msg)

	case tea.KeyMsg:
		return m.onKey(msg)

	case tea.MouseMsg:
		return m.onMouse(msg)
	}
	return m, nil
}

func (m *Model) onStageDone(msg stageDoneMsg) (tea.Model, tea.Cmd) {
	st := &m.states[msg.id]
	st.res, st.err, st.report = msg.res, msg.err, msg.report
	st.status = statusDone
	if msg.err != nil {
		st.status = statusFailed
		m.auto = false
	}
	if msg.id == m.cur {
		m.resetMap()
		m.refresh(true)
	}
	if m.auto {
		if id, ok := m.nextIdle(); ok {
			return m, m.show(id)
		}
		m.auto = false
	}
	return m, nil
}

func (m *Model) onKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.status = ""
	key := msg.String()
	switch key {
	case "q", "ctrl+c":
		m.cancel()
		return m, tea.Quit
	case "n", "enter":
		return m, m.next()
	case "a":
		m.auto = true
		return m, m.next()
	case "x":
		return m, m.show(clang.Executable)
	case "s", "esc":
		m.auto = false
		m.status = "stopped: press n for the next stage, or x to jump to the executable"
		return m, nil
	case "tab", "shift+tab":
		if m.isELFView() {
			step := 1
			if key == "shift+tab" {
				step = len(tabNames) - 1
			}
			m.tab = viewTab((int(m.tab) + step) % len(tabNames))
			m.refresh(true)
		}
		return m, nil
	}
	if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
		if i := int(key[0] - '1'); i < len(clang.Stages) {
			return m, m.show(clang.StageID(i))
		}
	}

	if m.isELFView() && m.tab == tabMap {
		m.mapKey(key)
		return m, nil
	}
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return m, cmd
}

func (m *Model) onMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		if m.isELFView() && m.tab == tabMap {
			delta := 3
			if msg.Button == tea.MouseButtonWheelUp {
				delta = -3
			}
			m.scrollMap(delta)
			return m, nil
		}
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return m, cmd
	case tea.MouseButtonLeft:
		return m, m.click(msg.X, msg.Y)
	}
	return m, nil
}

// click routes a left click (screen coordinates) to the sidebar or content pane.
func (m *Model) click(x, y int) tea.Cmd {
	switch {
	case x < sidebarW:
		return m.clickSidebar(y)
	case x == sidebarW: // divider
		return nil
	}
	m.clickContent(x-sidebarW-1, y-1) // content pane starts below the title bar
	return nil
}

func (m *Model) clickSidebar(y int) tea.Cmd {
	n := len(clang.Stages)
	if i := y - stageRowY(0); i >= 0 && i < n {
		return m.show(clang.StageID(i))
	}
	switch y - buttonRowY(0) {
	case 0:
		return m.next()
	case 1:
		m.auto = true
		return m.next()
	case 2:
		return m.show(clang.Executable)
	case 3:
		m.auto = false
		m.status = "stopped"
	}
	return nil
}

func (m *Model) clickContent(cx, cy int) {
	if !m.isELFView() {
		return
	}
	if cy == elfTabRow {
		if t, ok := tabAt(cx); ok {
			m.tab = t
			m.refresh(true)
		}
		return
	}
	if m.tab == tabMap {
		m.mapClick(cx, cy)
	}
}

// ---- state helpers ----------------------------------------------------------

func (m *Model) contentW() int { return max(1, m.width-sidebarW-1) }
func (m *Model) bodyH() int    { return max(1, m.height-2) } // minus title and help bars

// isELFView reports whether the content pane shows a parsed ELF report.
func (m *Model) isELFView() bool {
	st := m.states[m.cur]
	return m.cur.IsELF() && st.status == statusDone && st.report != nil
}

func (m *Model) report() *readelf.Report { return m.states[m.cur].report }

// refresh recomputes the viewport for the current stage / tab.
func (m *Model) refresh(resetTop bool) {
	if m.width == 0 {
		return
	}
	w, h := m.contentW(), m.bodyH()
	switch {
	case m.isELFView() && m.tab != tabMap:
		rep := m.report()
		m.vp.Width, m.vp.Height = w, max(1, h-elfHeadRows)
		switch m.tab {
		case tabSymbols:
			m.vp.SetContent(symbolsText(rep))
		case tabRelocs:
			m.vp.SetContent(relocsText(rep))
		default:
			m.vp.SetContent(headerText(rep))
		}
	case m.isELFView():
		// the segment map draws itself; the viewport is unused
	default:
		m.vp.Width, m.vp.Height = w, max(1, h-textHeadRows)
		m.vp.SetContent(m.textBody(w))
	}
	if resetTop {
		m.vp.GotoTop()
	}
}

// textBody is the scrollable text for a non-ELF view (or an ELF stage that failed).
func (m *Model) textBody(w int) string {
	st := m.states[m.cur]
	info := m.cur.Info()
	warnings := ""
	for _, warning := range st.res.Warnings {
		warnings += errStyle.Render("warning: "+warning) + "\n"
	}
	switch st.status {
	case statusIdle:
		return dimStyle.Render("Not run yet.\n\nPress n / Enter, or click this stage, to run it.\nPress x to skip ahead and build the final executable.") +
			"\n\n" + lipgloss.NewStyle().Width(max(10, w-2)).Render(info.About)
	case statusRunning:
		return dimStyle.Render("Running clang...")
	case statusFailed:
		return warnings + errStyle.Render(fmt.Sprintf("stage failed: %v", st.err)) + "\n\n" + st.res.Output
	}
	return warnings + st.res.Output
}

func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i > 0 {
		return s[:i+1]
	}
	return s
}
