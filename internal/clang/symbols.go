package clang

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Decl is a named declaration the parser saw in the user's own file.
type Decl struct {
	Line    int
	Kind    string // function, variable, parameter, typedef, struct/union, enum, enumerator, field
	Scope   string // file, block, param, field, enumerator
	Name    string
	Type    string
	Storage string // static / extern, when present
}

// IRGlobal is a module-level symbol in the emitted LLVM IR.
type IRGlobal struct {
	Kind   string // define, declare, global
	Name   string
	Detail string // linkage, visibility, type...
}

var (
	// "|-FunctionDecl 0x55.. <rest>"  (prefix is the tree-drawing glyphs)
	declRe = regexp.MustCompile("^([| \x60-]*)(\\w+Decl) (0x[0-9a-f]+) (.*)$")
	// A full "file:line:col" or "line:line:col" location; "col:N" is column-only.
	locRe  = regexp.MustCompile(`(?:^|[\s<,])([^\s<>,:']+):(\d+):(\d+)`)
	typeRe = regexp.MustCompile(`'([^']*)'`)

	declKinds = map[string]string{
		"FunctionDecl":     "function",
		"VarDecl":          "variable",
		"ParmVarDecl":      "parameter",
		"TypedefDecl":      "typedef",
		"RecordDecl":       "struct/union",
		"EnumDecl":         "enum",
		"EnumConstantDecl": "enumerator",
		"FieldDecl":        "field",
	}
	declModifiers = map[string]bool{
		"used": true, "referenced": true, "invalid": true, "constexpr": true,
		"struct": true, "union": true, "class": true,
	}

	irFuncRe = regexp.MustCompile(`^(define|declare)\s+(.*?)@("[^"]+"|[\w.$-]+)\(`)
	irVarRe  = regexp.MustCompile(`^@("[^"]+"|[\w.$-]+)\s*=\s*(.*)$`)
)

// ParseASTDecls extracts declarations that live in srcFile from an -ast-dump.
// clang prints a file name only when it changes from the previous location, so
// we track the "current file" across lines to know where each declaration is.
func ParseASTDecls(astDump, srcFile string) []Decl {
	var decls []Decl
	curFile, curLine := "", 0
	for _, line := range strings.Split(astDump, "\n") {
		for _, m := range locRe.FindAllStringSubmatch(line, -1) {
			curLine, _ = strconv.Atoi(m[2])
			if m[1] != "line" {
				curFile = m[1]
			}
		}
		m := declRe.FindStringSubmatch(line)
		if m == nil || curFile != srcFile {
			continue
		}
		kind, ok := declKinds[m[2]]
		if !ok {
			continue
		}
		if d, ok := parseDecl(m[1], m[2], kind, m[4], curLine); ok {
			decls = append(decls, d)
		}
	}
	return decls
}

func parseDecl(prefix, clangKind, kind, rest string, line int) (Decl, bool) {
	// Skip "prev 0x.. " / "parent 0x.. " back-references.
	for strings.HasPrefix(rest, "prev ") || strings.HasPrefix(rest, "parent ") {
		parts := strings.SplitN(rest, " ", 3)
		if len(parts) < 3 {
			return Decl{}, false
		}
		rest = parts[2]
	}
	if !strings.HasPrefix(rest, "<") || strings.HasPrefix(rest, "<<invalid sloc>>") {
		return Decl{}, false // implicit / compiler-generated
	}
	end := closingAngle(rest)
	if end < 0 {
		return Decl{}, false
	}
	rest = rest[end:]
	fields := strings.Fields(rest)

	// fields[0] is the declaration's own location; skip it and modifiers.
	i := 1
	for i < len(fields) && (declModifiers[fields[i]] || strings.HasPrefix(fields[i], "<")) {
		i++
	}
	if i > len(fields) || (len(fields) > 1 && fields[1] == "implicit") {
		return Decl{}, false
	}
	d := Decl{Line: line, Kind: kind}
	if i < len(fields) && !strings.HasPrefix(fields[i], "'") && fields[i] != "definition" {
		d.Name = fields[i]
	}
	if m := typeRe.FindStringSubmatch(rest); m != nil {
		d.Type = m[1]
	}
	for _, f := range fields {
		if f == "static" || f == "extern" {
			d.Storage = f
		}
	}

	switch clangKind {
	case "ParmVarDecl":
		d.Scope = "param"
	case "FieldDecl":
		d.Scope = "field"
	case "EnumConstantDecl":
		d.Scope = "enumerator"
	default:
		d.Scope = "block"
		if len(prefix) <= 2 {
			d.Scope = "file"
		}
	}
	return d, true
}

// closingAngle returns the index just past the '>' matching the leading '<'.
func closingAngle(s string) int {
	depth := 0
	for i, c := range s {
		switch c {
		case '<':
			depth++
		case '>':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

// ParseIRGlobals lists functions and global variables from LLVM IR text.
func ParseIRGlobals(ir string) []IRGlobal {
	var out []IRGlobal
	for _, line := range strings.Split(ir, "\n") {
		if m := irFuncRe.FindStringSubmatch(line); m != nil {
			out = append(out, IRGlobal{Kind: m[1], Name: m[3], Detail: strings.TrimSpace(m[2])})
		} else if m := irVarRe.FindStringSubmatch(line); m != nil {
			out = append(out, IRGlobal{Kind: "global", Name: m[1], Detail: clip(m[2], 70)})
		}
	}
	return out
}

// FormatSymbols renders both symbol views as text.
func FormatSymbols(decls []Decl, globals []IRGlobal) string {
	var b strings.Builder
	b.WriteString("Declarations seen by the parser (this source file only)\n\n")
	fmt.Fprintf(&b, "%5s  %-13s %-10s %-22s %-8s %s\n", "LINE", "KIND", "SCOPE", "NAME", "STORAGE", "TYPE")
	for _, d := range decls {
		name := d.Name
		if name == "" {
			name = "(unnamed)"
		}
		fmt.Fprintf(&b, "%5d  %-13s %-10s %-22s %-8s %s\n", d.Line, d.Kind, d.Scope, clip(name, 22), d.Storage, d.Type)
	}
	if len(decls) == 0 {
		b.WriteString("  (none found)\n")
	}

	b.WriteString("\nLLVM IR module symbols (what CodeGen hands to the back end)\n\n")
	fmt.Fprintf(&b, "%-8s %-24s %s\n", "KIND", "NAME", "LINKAGE / TYPE")
	for _, g := range globals {
		fmt.Fprintf(&b, "%-8s %-24s %s\n", g.Kind, clip(g.Name, 24), g.Detail)
	}
	if len(globals) == 0 {
		b.WriteString("  (none found)\n")
	}
	b.WriteString("\nNote: 'declare' = referenced but not defined here (becomes an UNDEF symbol,\n" +
		"resolved by the linker); 'define'/'global' = defined here (a symbol in .symtab).\n")
	return b.String()
}
