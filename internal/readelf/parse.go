package readelf

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	// [ 1] .interp  PROGBITS  0000000000000318 000318 00001c 00   A  0   0  1
	sectionRe = regexp.MustCompile(`^\s*\[\s*(\d+)\]\s+(\S+)\s+(\S+)\s+([0-9a-f]+)\s+([0-9a-f]+)\s+([0-9a-f]+)\s+([0-9a-f]+)(?:\s+([A-Za-z]+))?\s+(\d+)\s+(\d+)\s+(\d+)\s*$`)
	// Symbol table '.symtab' contains 36 entries:
	symTableRe = regexp.MustCompile(`^Symbol table '([^']+)' contains (\d+) entr`)
	// Relocation section '.rela.text' at offset 0x188 contains 4 entries:
	relocTableRe = regexp.MustCompile(`^Relocation section '([^']+)' at offset (0x[0-9a-fA-F]+) contains (\d+) entr`)
	// 02     .interp .note.gnu.property
	mappingRe = regexp.MustCompile(`^\s+(\d+)\s*(.*)$`)
)

func parseSections(out string) []Section {
	var secs []Section
	for _, line := range strings.Split(out, "\n") {
		m := sectionRe.FindStringSubmatch(line)
		if m == nil {
			continue // headers, key to flags, and the empty-named null section
		}
		secs = append(secs, Section{
			Index:  atoi(m[1]),
			Name:   m[2],
			Type:   m[3],
			Addr:   parseHex(m[4]),
			Offset: parseHex(m[5]),
			Size:   parseHex(m[6]),
			EntSz:  parseHex(m[7]),
			Flags:  m[8],
			Link:   uint64(atoi(m[9])),
			Info:   uint64(atoi(m[10])),
			Align:  uint64(atoi(m[11])),
		})
	}
	return secs
}

func parseSegments(out string) []Segment {
	var (
		segs      []Segment
		inMapping bool
	)
	for _, line := range strings.Split(out, "\n") {
		trim := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trim, "Section to Segment mapping"):
			inMapping = true
		case inMapping:
			if m := mappingRe.FindStringSubmatch(line); m != nil {
				if idx := atoi(m[1]); idx < len(segs) {
					segs[idx].sectionNames = strings.Fields(m[2])
				}
			}
		case strings.HasPrefix(trim, "[Requesting program interpreter:"):
			if len(segs) > 0 {
				segs[len(segs)-1].Interp = strings.TrimSuffix(strings.TrimPrefix(trim, "[Requesting program interpreter: "), "]")
			}
		default:
			if s, ok := parseProgramHeader(line, len(segs)); ok {
				segs = append(segs, s)
			}
		}
	}
	return segs
}

// parseProgramHeader reads:
//
//	LOAD  0x001000 0x0000000000001000 0x0000000000001000 0x000225 0x000225 R E 0x1000
//
// The flags column holds spaces ("R E"), so it is everything between the
// sixth numeric field and the final alignment field.
func parseProgramHeader(line string, idx int) (Segment, bool) {
	f := strings.Fields(line)
	if len(f) < 8 || !strings.HasPrefix(f[1], "0x") || !strings.HasPrefix(f[len(f)-1], "0x") {
		return Segment{}, false
	}
	for _, v := range f[1:6] {
		if !strings.HasPrefix(v, "0x") {
			return Segment{}, false
		}
	}
	return Segment{
		Index:  idx,
		Type:   f[0],
		Offset: parseHex(f[1]),
		VAddr:  parseHex(f[2]),
		PAddr:  parseHex(f[3]),
		FileSz: parseHex(f[4]),
		MemSz:  parseHex(f[5]),
		Flags:  strings.Join(f[6:len(f)-1], " "),
		Align:  parseHex(f[len(f)-1]),
	}, true
}

func parseSymbols(out string) []SymbolTable {
	var tables []SymbolTable
	for _, line := range strings.Split(out, "\n") {
		if m := symTableRe.FindStringSubmatch(line); m != nil {
			tables = append(tables, SymbolTable{Name: m[1]})
			continue
		}
		if len(tables) == 0 {
			continue
		}
		// "    12: 0000000000001139    26 FUNC    GLOBAL DEFAULT   14 main"
		f := strings.Fields(line)
		if len(f) < 7 || !strings.HasSuffix(f[0], ":") {
			continue
		}
		num, err := strconv.Atoi(strings.TrimSuffix(f[0], ":"))
		if err != nil {
			continue
		}
		sym := Symbol{
			Num: num, Value: parseHex(f[1]), Size: parseNumber(f[2]),
			Type: f[3], Bind: f[4], Vis: f[5], Ndx: f[6],
		}
		if len(f) > 7 {
			sym.Name = f[7] // may carry a version suffix: puts@GLIBC_2.2.5
		}
		t := &tables[len(tables)-1]
		t.Symbols = append(t.Symbols, sym)
	}
	return tables
}

func parseRelocs(out string) []RelocTable {
	var tables []RelocTable
	for _, line := range strings.Split(out, "\n") {
		if m := relocTableRe.FindStringSubmatch(line); m != nil {
			tables = append(tables, RelocTable{Name: m[1], Offset: parseHex(m[2])})
			continue
		}
		if len(tables) == 0 {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 3 || !isHex(f[0]) || !isHex(f[1]) || !strings.HasPrefix(f[2], "R_") {
			continue // column header or blank line
		}
		r := Reloc{Offset: f[0], Info: f[1], Type: f[2]}
		rest := f[3:]
		switch {
		case len(rest) == 1: // e.g. R_X86_64_RELATIVE: only an addend
			r.Addend = rest[0]
		case len(rest) >= 2 && (rest[1] == "+" || rest[1] == "-"): // nameless symbol
			r.SymValue, r.Addend = rest[0], strings.Join(rest[1:], " ")
		case len(rest) >= 2:
			r.SymValue, r.SymName, r.Addend = rest[0], rest[1], strings.Join(rest[2:], " ")
		}
		t := &tables[len(tables)-1]
		t.Entries = append(t.Entries, r)
	}
	return tables
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

// parseHex parses hex with or without a 0x prefix.
func parseHex(s string) uint64 {
	n, _ := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 64)
	return n
}

// parseNumber parses readelf's symbol size: decimal, or 0x-prefixed hex when large.
func parseNumber(s string) uint64 {
	if strings.HasPrefix(s, "0x") {
		return parseHex(s)
	}
	n, _ := strconv.ParseUint(s, 10, 64)
	return n
}

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}
