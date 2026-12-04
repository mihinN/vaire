package ui

import (
	"fmt"
	"strings"

	"vaire/internal/readelf"
)

func symbolsText(rep *readelf.Report) string {
	if len(rep.Symbols) == 0 {
		return dimStyle.Render("no symbol tables (stripped binary?)")
	}
	var b strings.Builder
	for _, t := range rep.Symbols {
		b.WriteString(headStyle.Render(fmt.Sprintf("%s  (%d entries)", t.Name, len(t.Symbols))) + "\n")
		fmt.Fprintf(&b, "%5s  %-16s %6s  %-8s %-7s %-9s %-24s %s\n", "NUM", "VALUE", "SIZE", "TYPE", "BIND", "VIS", "NDX / SECTION", "NAME")
		for _, s := range t.Symbols {
			ndx := s.Ndx
			if sec := rep.SectionName(s.Ndx); sec != "" {
				ndx += " " + sec
			}
			fmt.Fprintf(&b, "%5d  %016x %6d  %-8s %-7s %-9s %-24s %s\n", s.Num, s.Value, s.Size, s.Type, s.Bind, s.Vis, ndx, s.Name)
		}
		b.WriteString("\n")
	}
	b.WriteString(dimStyle.Render("UND = undefined here, resolved by the linker / dynamic loader.  ABS = absolute value.  COM = common."))
	return b.String()
}

func relocsText(rep *readelf.Report) string {
	if len(rep.Relocs) == 0 {
		return dimStyle.Render("no relocation entries in this file")
	}
	var b strings.Builder
	for _, t := range rep.Relocs {
		title := fmt.Sprintf("%s  (%d entries, file offset 0x%x)", t.Name, len(t.Entries), t.Offset)
		if target := t.AppliesTo(); target != "" {
			title = fmt.Sprintf("%s  patches %s  (%d entries, file offset 0x%x)", t.Name, target, len(t.Entries), t.Offset)
		}
		b.WriteString(headStyle.Render(title) + "\n")
		fmt.Fprintf(&b, "%-16s  %-20s  %-16s  %-28s  %-8s  %s\n", "OFFSET", "TYPE", "SYM VALUE", "SYMBOL", "ADDEND", "INFO")
		for _, r := range t.Entries {
			name := r.SymName
			if name == "" {
				name = "-"
			}
			fmt.Fprintf(&b, "%-16s  %-20s  %-16s  %-28s  %-8s  %s\n", r.Offset, r.Type, dash(r.SymValue), name, r.Addend, r.Info)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func headerText(rep *readelf.Report) string {
	out := ""
	for _, w := range rep.Warnings {
		out += errStyle.Render("warning: "+w) + "\n"
	}
	return out + rep.Raw.Header
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
