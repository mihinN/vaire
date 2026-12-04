// Package readelf extracts the data that only exists once code has been
// assembled and linked - section headers, program headers (segments), the
// section->segment mapping, symbol tables and relocation entries - by parsing
// the output of GNU readelf. It deliberately knows nothing about clang.
package readelf

import (
	"strconv"
	"strings"
)

// Report is everything readelf can tell us about one ELF file.
type Report struct {
	Path     string
	Sections []Section // without the null section 0
	Segments []Segment // empty for relocatable objects (.o)
	Symbols  []SymbolTable
	Relocs   []RelocTable
	Warnings []string
	Raw      Raw
}

// Raw keeps readelf's unparsed output for each query.
type Raw struct {
	Header, Sections, Segments, Symbols, Relocs string
}

// Section is one section header.
type Section struct {
	Index  int // ELF section index
	Name   string
	Type   string
	Addr   uint64
	Offset uint64
	Size   uint64
	EntSz  uint64
	Flags  string
	Link   uint64
	Info   uint64
	Align  uint64

	SegPos []int // positions in Report.Segments that contain this section
}

// Segment is one program header.
type Segment struct {
	Index  int
	Type   string
	Offset uint64
	VAddr  uint64
	PAddr  uint64
	FileSz uint64
	MemSz  uint64
	Flags  string
	Align  uint64
	Interp string

	SecPos []int // positions in Report.Sections contained in this segment

	sectionNames []string // as listed by readelf, resolved by link()
}

// Symbol is one symbol table entry.
type Symbol struct {
	Num                  int
	Value, Size          uint64
	Type, Bind, Vis, Ndx string
	Name                 string
}

// SymbolTable is a .symtab or .dynsym.
type SymbolTable struct {
	Name    string
	Symbols []Symbol
}

// Reloc is one relocation entry.
type Reloc struct {
	Offset, Info string
	Type         string
	SymValue     string
	SymName      string
	Addend       string // "+ 0", "- 4", or a bare value for symbol-less relocs
}

// RelocTable is one .rela.* / .rel.* section.
type RelocTable struct {
	Name    string
	Offset  uint64
	Entries []Reloc
}

// AppliesTo names the section a relocation section patches (".rela.text" -> ".text").
func (t RelocTable) AppliesTo() string {
	switch {
	case strings.HasPrefix(t.Name, ".rela."):
		return strings.TrimPrefix(t.Name, ".rela")
	case strings.HasPrefix(t.Name, ".rel."):
		return strings.TrimPrefix(t.Name, ".rel")
	}
	return ""
}

// SectionName resolves a symbol's Ndx column ("14", "UND", "ABS") to a section name.
func (r *Report) SectionName(ndx string) string {
	n, err := strconv.Atoi(ndx)
	if err != nil {
		return ""
	}
	for _, s := range r.Sections {
		if s.Index == n {
			return s.Name
		}
	}
	return ""
}

// link resolves segment->section names into positions in both directions.
func (r *Report) link() {
	byName := make(map[string]int, len(r.Sections))
	for i, s := range r.Sections {
		if _, dup := byName[s.Name]; !dup { // duplicate names are rare; first wins
			byName[s.Name] = i
		}
	}
	for si := range r.Segments {
		seg := &r.Segments[si]
		for _, name := range seg.sectionNames {
			if pos, ok := byName[name]; ok {
				seg.SecPos = append(seg.SecPos, pos)
				r.Sections[pos].SegPos = append(r.Sections[pos].SegPos, si)
			}
		}
	}
}

var sectionFlagNames = map[byte]string{
	'W': "write", 'A': "alloc", 'X': "execute", 'M': "merge", 'S': "strings",
	'I': "info", 'L': "link-order", 'G': "group", 'T': "TLS", 'C': "compressed",
	'O': "os-specific", 'E': "exclude", 'R': "retain", 'l': "large", 'p': "processor-specific",
}

// DescribeSectionFlags expands "AX" to "alloc, execute".
func DescribeSectionFlags(flags string) string {
	var parts []string
	for i := 0; i < len(flags); i++ {
		if n, ok := sectionFlagNames[flags[i]]; ok {
			parts = append(parts, n)
		}
	}
	return strings.Join(parts, ", ")
}

// DescribeSegmentFlags expands "R E" to "read, execute".
func DescribeSegmentFlags(flags string) string {
	var parts []string
	for _, c := range flags {
		switch c {
		case 'R':
			parts = append(parts, "read")
		case 'W':
			parts = append(parts, "write")
		case 'E':
			parts = append(parts, "execute")
		}
	}
	return strings.Join(parts, ", ")
}
