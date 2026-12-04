package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"vaire/internal/readelf"
)

// The segment map shows program headers (segments) on the left and section
// headers on the right, row-aligned, with a drawn connector between the
// selected item and everything it is linked to:
//
//	01 LOAD  R E  0x1000  ─┬─ ┌─  .init
//	02 LOAD  R    0x2000   │  ├─  .text
//	                       └──┴─  ...
const (
	connW        = 3 // width of the connector column between the two lists
	mapHeaderRow = 1 // column-title row above the lists
	detailRows   = 8 // rule + 7 lines of detail below the lists
)

type mapGeometry struct {
	top    int // content-pane row of the first list item
	rows   int // visible list rows
	leftW  int
	rightW int
}

func (m *Model) geometry() mapGeometry {
	w, h := m.contentW(), m.bodyH()
	top := elfHeadRows + mapHeaderRow
	left := (w - connW) * 2 / 5
	return mapGeometry{top: top, rows: max(3, h-top-detailRows), leftW: left, rightW: w - connW - left}
}

func (m *Model) resetMap() {
	m.scroll, m.selSeg, m.selSec = 0, 0, 0
	m.focus = focusSegments
	if rep := m.report(); rep == nil || len(rep.Segments) == 0 {
		m.focus = focusSections // relocatable objects have no segments
	}
}

func mapRowCount(rep *readelf.Report) int { return max(len(rep.Segments), len(rep.Sections)) }

func (m *Model) scrollMap(delta int) {
	rep := m.report()
	if rep == nil {
		return
	}
	maxScroll := max(0, mapRowCount(rep)-m.geometry().rows)
	m.scroll = min(max(m.scroll+delta, 0), maxScroll)
}

func (m *Model) ensureVisible(row int) {
	rows := m.geometry().rows
	switch {
	case row < m.scroll:
		m.scroll = row
	case row >= m.scroll+rows:
		m.scroll = row - rows + 1
	}
	m.scrollMap(0)
}

func (m *Model) moveSel(delta int) {
	rep := m.report()
	if m.focus == focusSegments && len(rep.Segments) > 0 {
		m.selSeg = min(max(m.selSeg+delta, 0), len(rep.Segments)-1)
		m.ensureVisible(m.selSeg)
	} else if m.focus == focusSections && len(rep.Sections) > 0 {
		m.selSec = min(max(m.selSec+delta, 0), len(rep.Sections)-1)
		m.ensureVisible(m.selSec)
	}
}

func (m *Model) mapKey(key string) {
	rep := m.report()
	page := m.geometry().rows
	switch key {
	case "up", "k":
		m.moveSel(-1)
	case "down", "j":
		m.moveSel(1)
	case "left", "h":
		if len(rep.Segments) > 0 {
			m.focus = focusSegments
		}
	case "right", "l":
		if len(rep.Sections) > 0 {
			m.focus = focusSections
		}
	case "pgup":
		m.scrollMap(-page)
	case "pgdown":
		m.scrollMap(page)
	case "home":
		m.scroll = 0
	case "end":
		m.scrollMap(1 << 20)
	}
}

// mapClick selects the segment or section under (cx, cy) in content coordinates.
func (m *Model) mapClick(cx, cy int) {
	rep := m.report()
	g := m.geometry()
	if cy < g.top || cy >= g.top+g.rows {
		return
	}
	row := m.scroll + cy - g.top
	switch {
	case cx < g.leftW:
		if row < len(rep.Segments) {
			m.selSeg, m.focus = row, focusSegments
		}
	case cx >= g.leftW+connW:
		if row < len(rep.Sections) {
			m.selSec, m.focus = row, focusSections
		}
	}
}

// links returns the list rows connected to the current selection:
// the anchor row on the selected side and the linked rows on the other side.
func (m *Model) links(rep *readelf.Report) (anchor int, linked []int, onSegments bool) {
	if m.focus == focusSegments && len(rep.Segments) > 0 {
		return m.selSeg, rep.Segments[m.selSeg].SecPos, true
	}
	if len(rep.Sections) > 0 {
		return m.selSec, rep.Sections[m.selSec].SegPos, false
	}
	return -1, nil, false
}

func (m *Model) renderMap(rep *readelf.Report, w int) string {
	g := m.geometry()
	anchor, linked, onSegments := m.links(rep)

	linkedSet := make(map[int]bool, len(linked))
	lo, hi := anchor, anchor
	for _, r := range linked {
		linkedSet[r] = true
		lo, hi = min(lo, r), max(hi, r)
	}

	var out []string
	out = append(out, dimStyle.Render(padTrunc("SEGMENTS  (program headers)", g.leftW)+strings.Repeat(" ", connW)+"SECTIONS  (section headers)"))

	total := mapRowCount(rep)
	for i := 0; i < g.rows; i++ {
		row := m.scroll + i
		if row >= total {
			out = append(out, "")
			continue
		}
		left, right := plainCell("", g.leftW), plainCell("", g.rightW)
		if row < len(rep.Segments) {
			style := lipgloss.NewStyle()
			switch {
			case onSegments && row == anchor:
				style = selStyle
			case !onSegments && linkedSet[row]:
				style = linkStyle
			}
			left = style.Render(padTrunc(segmentLabel(rep.Segments[row]), g.leftW))
		}
		if row < len(rep.Sections) {
			style := lipgloss.NewStyle()
			switch {
			case !onSegments && row == anchor:
				style = selStyle
			case onSegments && linkedSet[row]:
				style = linkStyle
			}
			right = style.Render(padTrunc(sectionLabel(rep, rep.Sections[row]), g.rightW))
		}

		// Connector: arms attach on the side that holds the linked rows.
		leftArm, rightArm := false, false
		if onSegments {
			leftArm, rightArm = row == anchor, linkedSet[row]
		} else {
			leftArm, rightArm = linkedSet[row], row == anchor
		}
		inSpan := anchor >= 0 && row >= lo && row <= hi
		out = append(out, left+connector(leftArm, rightArm, inSpan && row > lo, inSpan && row < hi)+right)
	}

	out = append(out, dimStyle.Render(strings.Repeat("─", w)))
	detail := m.detailLines(rep, w)
	for len(detail) < detailRows-1 {
		detail = append(detail, "")
	}
	out = append(out, detail[:detailRows-1]...)
	return strings.Join(out, "\n")
}

func plainCell(s string, w int) string { return padTrunc(s, w) }

func padTrunc(s string, w int) string {
	r := []rune(s)
	if len(r) > w {
		if w < 1 {
			return ""
		}
		return string(r[:w-1]) + "~"
	}
	return s + strings.Repeat(" ", w-len(r))
}

// connector draws one 3-cell row of the link graph between the two lists.
func connector(left, right, up, down bool) string {
	arm := func(on bool) string {
		if on {
			return "─"
		}
		return " "
	}
	var mid string
	switch {
	case up && down:
		mid = pick(left, right, "┼", "┤", "├", "│")
	case down:
		mid = pick(left, right, "┬", "┐", "┌", " ")
	case up:
		mid = pick(left, right, "┴", "┘", "└", " ")
	default:
		mid = pick(left, right, "─", "─", "─", " ")
	}
	return arm(left) + mid + arm(right)
}

func pick(left, right bool, both, l, r, none string) string {
	switch {
	case left && right:
		return both
	case left:
		return l
	case right:
		return r
	}
	return none
}

func segmentLabel(s readelf.Segment) string {
	return fmt.Sprintf("%02d %-13s %-3s 0x%x", s.Index, s.Type, s.Flags, s.VAddr)
}

func sectionLabel(rep *readelf.Report, s readelf.Section) string {
	where := "file only"
	if len(rep.Segments) == 0 {
		where = ""
	}
	if len(s.SegPos) > 0 {
		ids := make([]string, len(s.SegPos))
		for i, p := range s.SegPos {
			ids[i] = fmt.Sprintf("%02d", rep.Segments[p].Index)
		}
		where = "seg " + strings.Join(ids, ",")
	}
	return fmt.Sprintf("%2d %-20s %-10s %s", s.Index, s.Name, s.Type, where)
}

var segmentHints = map[string]string{
	"PHDR":         "describes the program header table itself",
	"INTERP":       "names the dynamic loader that starts this program",
	"LOAD":         "mapped into memory by the loader at VirtAddr with these permissions",
	"DYNAMIC":      "dynamic-linking information (the .dynamic section)",
	"NOTE":         "auxiliary note data (build-id, ABI tag...)",
	"GNU_EH_FRAME": "exception-unwinding lookup table",
	"GNU_STACK":    "stack permissions only; holds no sections",
	"GNU_RELRO":    "made read-only by the loader once relocations are applied",
	"GNU_PROPERTY": "CPU feature properties",
	"TLS":          "thread-local storage template",
}

func (m *Model) detailLines(rep *readelf.Report, w int) []string {
	var l []string
	wrap := func(s string) {
		l = append(l, strings.Split(lipgloss.NewStyle().Width(max(10, w)).Render(s), "\n")...)
	}
	switch {
	case m.focus == focusSegments && len(rep.Segments) > 0:
		s := rep.Segments[m.selSeg]
		l = append(l, headStyle.Render(fmt.Sprintf("Segment %02d  %s", s.Index, s.Type))+
			dimStyle.Render(fmt.Sprintf("   flags %s (%s)   align 0x%x", s.Flags, readelf.DescribeSegmentFlags(s.Flags), s.Align)))
		l = append(l, fmt.Sprintf("file:   offset 0x%x  size 0x%x", s.Offset, s.FileSz))
		l = append(l, fmt.Sprintf("memory: vaddr  0x%x  size 0x%x", s.VAddr, s.MemSz))
		if s.MemSz > s.FileSz {
			l = append(l, dimStyle.Render(fmt.Sprintf("memory size exceeds file size: the last 0x%x bytes are zero-filled at load time (.bss)", s.MemSz-s.FileSz)))
		}
		if s.Interp != "" {
			l = append(l, "interpreter: "+s.Interp)
		}
		if hint := segmentHints[s.Type]; hint != "" {
			l = append(l, dimStyle.Render(hint))
		}
		names := make([]string, len(s.SecPos))
		for i, p := range s.SecPos {
			names[i] = rep.Sections[p].Name
		}
		if len(names) == 0 {
			wrap("contains no sections")
		} else {
			wrap("contains: " + strings.Join(names, " "))
		}
	case len(rep.Sections) > 0:
		s := rep.Sections[m.selSec]
		l = append(l, headStyle.Render(fmt.Sprintf("Section [%d] %s  %s", s.Index, s.Name, s.Type))+
			dimStyle.Render(fmt.Sprintf("   flags %s (%s)", dash(s.Flags), readelf.DescribeSectionFlags(s.Flags))))
		l = append(l, fmt.Sprintf("addr 0x%x  file offset 0x%x  size 0x%x  entsize 0x%x  align %d", s.Addr, s.Offset, s.Size, s.EntSz, s.Align))
		l = append(l, dimStyle.Render(fmt.Sprintf("link %d  info %d", s.Link, s.Info)))
		switch {
		case len(rep.Segments) == 0:
			wrap("Relocatable object: no program headers yet. The linker decides which segment each section ends up in.")
		case len(s.SegPos) == 0:
			wrap("Not part of any segment: this section exists only in the file (symbols, strings, debug info) and is never loaded into memory.")
		default:
			for _, p := range s.SegPos {
				seg := rep.Segments[p]
				l = append(l, fmt.Sprintf("in segment %02d  %s  %s", seg.Index, seg.Type, seg.Flags))
			}
		}
	default:
		l = append(l, dimStyle.Render("no sections found"))
	}
	return l
}
