package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"vaire/internal/clang"
)

// Screen layout (all coordinates are terminal cells, origin top-left):
//
//	y=0        title bar
//	y=1..H-2   body: sidebar (x < sidebarW) | divider | content pane
//	y=H-1      help bar
//
// The same helpers draw the UI and hit-test clicks, so they cannot drift apart.
const (
	textHeadRows = 4 // title, summary, command, rule
	elfHeadRows  = 3 // title, command, tab bar
	elfTabRow    = 2 // tab bar row inside the content pane
)

// stageRowY is the screen row of the i-th stage in the sidebar.
func stageRowY(i int) int { return 2 + i }

// buttonRowY is the screen row of the k-th sidebar button.
func buttonRowY(k int) int { return stageRowY(len(clang.Stages)) + 1 + k }

func (m *Model) View() string {
	if m.width == 0 {
		return ""
	}
	if m.width < minWidth || m.height < minHeight {
		return fmt.Sprintf("Terminal too small (%dx%d): vaire needs at least %dx%d.", m.width, m.height, minWidth, minHeight)
	}
	h := m.bodyH()
	title := titleStyle.MaxWidth(m.width).Width(m.width).Render(
		fmt.Sprintf(" vaire  %s  %s ", m.runner.Source(), "· "+m.runner.Compiler()))
	divider := dimStyle.Render(strings.TrimSuffix(strings.Repeat("│\n", h), "\n"))
	body := lipgloss.JoinHorizontal(lipgloss.Top, m.renderSidebar(h), divider, m.renderContent(m.contentW(), h))
	help := helpStyle.MaxWidth(m.width).Render(" " + m.helpText())
	return title + "\n" + body + "\n" + help
}

func (m *Model) helpText() string {
	if m.status != "" {
		return m.status
	}
	base := "n next · a run all · x executable · s stop · 1-9 stage · q quit"
	if m.isELFView() {
		if m.tab == tabMap {
			return "click rows · ↑↓ ←→ select · tab view · " + base
		}
		return "tab view · ↑↓ scroll · " + base
	}
	return "↑↓ pgup/pgdn scroll · " + base
}

func (m *Model) renderSidebar(h int) string {
	lines := []string{dimStyle.Render(" STAGES  (click or 1-9)")}
	for i, info := range clang.Stages {
		st := m.states[i]
		glyph, styled := "○", "○"
		switch st.status {
		case statusRunning:
			glyph = m.spin.View()
			styled = glyph
		case statusDone:
			glyph, styled = "✓", okStyle.Render("✓")
		case statusFailed:
			glyph, styled = "✗", errStyle.Render("✗")
		}
		if clang.StageID(i) == m.cur {
			lines = append(lines, selStyle.Width(sidebarW).Render(fmt.Sprintf(" %s %d %s", glyph, i+1, info.Name)))
		} else {
			lines = append(lines, fmt.Sprintf(" %s %d %s", styled, i+1, info.Name))
		}
	}
	lines = append(lines, "")
	for _, b := range [numButtons][2]string{
		{"Next stage", "n"}, {"Run all", "a"}, {"Jump to executable", "x"}, {"Stop", "s"},
	} {
		lines = append(lines, btnStyle.Render(fmt.Sprintf(" ▸ %-19s%s", b[0], b[1])))
	}
	if m.auto {
		lines = append(lines, "", dimStyle.Render(" running all stages..."))
	}
	return lipgloss.NewStyle().Width(sidebarW).MaxWidth(sidebarW).Height(h).MaxHeight(h).Render(strings.Join(lines, "\n"))
}

func (m *Model) renderContent(w, h int) string {
	var s string
	if m.isELFView() {
		rep := m.report()
		st := m.states[m.cur]
		title := headStyle.Render(fmt.Sprintf("%d. %s", int(m.cur)+1, m.cur.Info().Name)) +
			okStyle.Render("   ✓ "+st.res.Duration.Round(time.Millisecond).String()) +
			dimStyle.Render("   "+rep.Path)
		command := cmdStyle.Render("$ " + st.res.Command)
		if len(rep.Warnings) > 0 && m.tab != tabHeader {
			command = errStyle.Render("Warning (see ELF header): " + rep.Warnings[0])
		}
		head := []string{title, command, renderTabs(m.tab)}
		body := m.vp.View()
		if m.tab == tabMap {
			body = m.renderMap(rep, w)
		}
		s = strings.Join(head, "\n") + "\n" + body
	} else {
		s = strings.Join(m.textHead(w), "\n") + "\n" + m.vp.View()
	}
	return lipgloss.NewStyle().MaxWidth(w).MaxHeight(h).Height(h).Render(s)
}

func (m *Model) textHead(w int) []string {
	info := m.cur.Info()
	st := m.states[m.cur]
	title := headStyle.Render(fmt.Sprintf("%d. %s", int(m.cur)+1, info.Name)) + dimStyle.Render("   clang "+info.Flags)
	switch st.status {
	case statusDone:
		title += okStyle.Render("   ✓ " + st.res.Duration.Round(time.Millisecond).String())
	case statusFailed:
		title += errStyle.Render("   ✗ failed")
	}
	cmd := dimStyle.Render("$ (not run yet)")
	if st.res.Command != "" {
		cmd = cmdStyle.Render("$ " + st.res.Command)
	}
	return []string{title, dimStyle.Render(firstSentence(info.About)), cmd, dimStyle.Render(strings.Repeat("─", w))}
}

func renderTabs(active viewTab) string {
	parts := make([]string, len(tabNames))
	for i, name := range tabNames {
		style := tabStyle
		if viewTab(i) == active {
			style = tabActiveStyle
		}
		parts[i] = style.Render(" " + name + " ")
	}
	return strings.Join(parts, " ")
}

// tabAt maps a content-pane x coordinate on the tab row to a tab.
func tabAt(cx int) (viewTab, bool) {
	x := 0
	for i, name := range tabNames {
		w := len(name) + 2
		if cx >= x && cx < x+w {
			return viewTab(i), true
		}
		x += w + 1
	}
	return 0, false
}
