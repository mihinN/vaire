package ui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"vaire/internal/clang"
)

const sampleC = `#include <stdio.h>
int g = 5;
int square(int n) { return n * n; }
int main(void) { printf("%d\n", square(g)); return 0; }
`

// settle runs commands the way the Bubble Tea runtime would, feeding results
// back into Update until no commands remain.
func settle(m *Model, cmd tea.Cmd) {
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case spinner.TickMsg:
		default:
			_, next := m.Update(msg)
			queue = append(queue, next)
		}
	}
}

func press(m *Model, key string) {
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	settle(m, cmd)
}

func click(m *Model, x, y int) {
	_, cmd := m.Update(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	settle(m, cmd)
}

func newTestModel(t *testing.T) *Model {
	t.Helper()
	for _, tool := range []string{"clang", "readelf"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed", tool)
		}
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "t.c")
	if err := os.WriteFile(src, []byte(sampleC), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := clang.NewRunner(clang.Config{Source: src, WorkDir: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	m := New(r)
	m.Update(tea.WindowSizeMsg{Width: 130, Height: 40})
	return m
}

func TestStepThenJumpToExecutable(t *testing.T) {
	m := newTestModel(t)
	settle(m, m.Init())
	if m.states[clang.Preprocess].status != statusDone {
		t.Fatalf("first stage should run on start, got status %d", m.states[clang.Preprocess].status)
	}
	if m.states[clang.Tokens].status != statusIdle {
		t.Fatal("later stages must wait for the user")
	}

	press(m, "n") // step: raw tokens
	if m.cur != clang.RawTokens || m.states[clang.RawTokens].status != statusDone {
		t.Fatalf("n should run the next stage, cur=%v", m.cur)
	}

	press(m, "x") // jump: skips tokens, AST, ... straight to the executable
	if m.cur != clang.Executable || !m.isELFView() {
		t.Fatalf("x should show the executable's ELF view (status %d)", m.states[clang.Executable].status)
	}
	if m.states[clang.Tokens].status != statusIdle {
		t.Error("jumping must not run the skipped stages")
	}

	view := m.View()
	if h := lipgloss.Height(view); h != 40 {
		t.Errorf("view height = %d, want 40", h)
	}
	if w := lipgloss.Width(view); w > 130 {
		t.Errorf("view width = %d exceeds terminal width", w)
	}
	for _, want := range []string{"LOAD", ".text", "SEGMENTS", "SECTIONS"} {
		if !strings.Contains(view, want) {
			t.Errorf("view is missing %q", want)
		}
	}
	t.Log("\n" + view)
}

func TestClickSegmentSectionAndTabs(t *testing.T) {
	m := newTestModel(t)
	press(m, "x")
	rep := m.report()
	g := m.geometry()

	// Click the executable-code LOAD segment (R E) in the left list.
	seg := -1
	for i, s := range rep.Segments {
		if s.Type == "LOAD" && s.Flags == "R E" {
			seg = i
		}
	}
	if seg < 0 || seg-m.scroll >= g.rows {
		t.Fatalf("no visible R E LOAD segment (seg=%d rows=%d)", seg, g.rows)
	}
	click(m, sidebarW+1+2, 1+g.top+seg-m.scroll)
	if m.focus != focusSegments || m.selSeg != seg {
		t.Fatalf("segment click not registered: focus=%v selSeg=%d want %d", m.focus, m.selSeg, seg)
	}
	var names []string
	for _, p := range rep.Segments[seg].SecPos {
		names = append(names, rep.Sections[p].Name)
	}
	if !strings.Contains(strings.Join(names, " "), ".text") {
		t.Errorf("R E segment should contain .text, has %v", names)
	}
	t.Log("\n" + m.View())

	// Click .text in the right list: the selection flips to sections and the
	// connector now points back at the containing segment.
	sec := -1
	for i, s := range rep.Sections {
		if s.Name == ".text" {
			sec = i
		}
	}
	click(m, sidebarW+1+g.leftW+connW+2, 1+g.top+sec-m.scroll)
	if m.focus != focusSections || m.selSec != sec {
		t.Fatalf("section click not registered: focus=%v selSec=%d want %d", m.focus, m.selSec, sec)
	}
	if got := rep.Sections[sec].SegPos; len(got) != 1 || got[0] != seg {
		t.Errorf(".text should map back to segment %d, got %v", seg, got)
	}

	// Tabs are clickable.
	click(m, sidebarW+1+len(tabNames[0])+2+1+2, 1+elfTabRow)
	if m.tab != tabSymbols || !strings.Contains(m.View(), "main") {
		t.Errorf("symbols tab not shown after click (tab=%v)", m.tab)
	}
	click(m, sidebarW+1+len(tabNames[0])+len(tabNames[1])+2*2+2+2, 1+elfTabRow)
	if m.tab != tabRelocs || !strings.Contains(m.View(), "R_X86_64") && !strings.Contains(m.View(), "R_") {
		t.Errorf("relocations tab not shown after click (tab=%v)", m.tab)
	}

	// Sidebar stages are clickable and run on demand.
	click(m, 3, stageRowY(int(clang.Tokens)))
	if m.cur != clang.Tokens || m.states[clang.Tokens].status != statusDone {
		t.Errorf("clicking a stage should show and run it, cur=%v", m.cur)
	}
}

func TestRunAllStopsAtEnd(t *testing.T) {
	m := newTestModel(t)
	settle(m, m.Init())
	press(m, "a")
	for i, st := range m.states {
		if st.status != statusDone {
			t.Errorf("stage %d not done after run-all: status %d err %v", i, st.status, st.err)
		}
	}
	if m.auto {
		t.Error("auto mode should switch itself off after the last stage")
	}
}

func TestTooSmallTerminal(t *testing.T) {
	m := newTestModel(t)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	if !strings.Contains(m.View(), "too small") {
		t.Error("expected a too-small message")
	}
}

func TestELFAnalysisStatus(t *testing.T) {
	m := newTestModel(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "readelf")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nif [ \"$2\" = \"$FAIL_QUERY\" ]; then exit 1; fi\necho table-$2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAIL_QUERY", "-s")
	press(m, "8")
	if !m.isELFView() || !strings.Contains(m.View(), "readelf -s failed") {
		t.Fatalf("missing partial ELF report: %s", m.View())
	}
	t.Setenv("FAIL_QUERY", "-h")
	press(m, "9")
	if m.states[clang.Executable].status != statusFailed || !strings.Contains(m.View(), "readelf -h") {
		t.Fatalf("missing header failure: %s", m.View())
	}
}

func TestQuitDrainsStageBeforeCleanup(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "example.c")
	cc := filepath.Join(dir, "compiler")
	if err := os.WriteFile(src, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cc, []byte("#!/bin/sh\necho ready > started\nsleep 30 &\nwait\n"), 0700); err != nil {
		t.Fatal(err)
	}
	r, err := clang.NewRunner(clang.Config{Compiler: cc, Source: src})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Cleanup() })
	m := New(r)
	defer m.Close()
	queued := m.runStage(clang.Object)
	done := make(chan stageDoneMsg, 1)
	go func() { done <- m.runStage(clang.Preprocess)().(stageDoneMsg) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("compiler failed to start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	press(m, "s")
	if m.ctx.Err() != nil {
		t.Fatal("Stop canceled the current stage")
	}
	press(m, "q")
	closed := make(chan struct{})
	go func() { m.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("quit did not drain compiler")
	}
	if err := r.Cleanup(); err != nil {
		t.Fatal(err)
	}
	if msg := <-done; !errors.Is(msg.err, context.Canceled) {
		t.Fatalf("active stage: %v", msg.err)
	}
	if msg := queued().(stageDoneMsg); !errors.Is(msg.err, context.Canceled) || msg.res.Command != "" {
		t.Fatalf("queued stage started after close: %+v", msg)
	}
}
