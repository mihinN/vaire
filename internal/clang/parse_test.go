package clang

import "testing"

func TestParseTokens(t *testing.T) {
	out := "identifier 'main'\t [StartOfLine] [LeadingSpace]\tLoc=<t.c:4:5>\n" +
		"raw_identifier 'include'\t\tLoc=<t.c:1:2>\n" +
		"unknown '''\t\tLoc=<t.c:2:1>\n" +
		"long 'long'\t [LeadingSpace]\tLoc=</usr/x.h:18:9 <Spelling=<built-in>:107:23>>\n" +
		"t.c:3:1: warning: something\n"
	toks, other := ParseTokens(out)
	if len(toks) != 4 || len(other) != 1 {
		t.Fatalf("got %d tokens, %d other lines", len(toks), len(other))
	}
	if g := toks[0]; g.Kind != "identifier" || g.Spelling != "main" || g.Flags != "StartOfLine LeadingSpace" || g.Loc != "t.c:4:5" {
		t.Errorf("token 0 wrong: %+v", g)
	}
	if toks[1].Flags != "" || toks[2].Spelling != "'" {
		t.Errorf("empty flags / quote spelling wrong: %+v %+v", toks[1], toks[2])
	}
	if toks[3].Loc != "/usr/x.h:18:9 <Spelling=<built-in>:107:23>" {
		t.Errorf("macro location wrong: %q", toks[3].Loc)
	}
}

const astSample = `TranslationUnit
TranslationUnitDecl 0x1 <<invalid sloc>> <invalid sloc>
|-TypedefDecl 0x2 <<invalid sloc>> <invalid sloc> implicit __int128_t '__int128'
|-TypedefDecl 0x3 </usr/include/x.h:10:1, col:20> col:20 size_t 'unsigned long'
|-RecordDecl 0x4 <t.c:4:1, line:6:1> line:4:8 struct point definition
| |-FieldDecl 0x5 <line:5:3, col:7> col:7 x 'int'
|-VarDecl 0x6 <line:8:1, col:20> col:12 used counter 'int' static cinit
|-FunctionDecl 0x7 prev 0x6 <line:12:1, col:30> col:5 square 'int (int)' extern
| |-ParmVarDecl 0x8 <col:12, col:16> col:16 used n 'int'
|-FunctionDecl 0x9 <line:14:1, line:18:1> line:14:5 main 'int (void)'
|   ` + "`" + `-VarDecl 0xa <line:15:3, col:10> col:7 r 'int'
`

func TestParseASTDecls(t *testing.T) {
	decls := ParseASTDecls(astSample, "t.c")
	want := []struct {
		name, kind, scope string
		line              int
	}{
		{"point", "struct/union", "file", 4},
		{"x", "field", "field", 5},
		{"counter", "variable", "file", 8},
		{"square", "function", "file", 12},
		{"n", "parameter", "param", 12},
		{"main", "function", "file", 14},
		{"r", "variable", "block", 15},
	}
	if len(decls) != len(want) {
		t.Fatalf("got %d decls, want %d: %+v", len(decls), len(want), decls)
	}
	for i, w := range want {
		d := decls[i]
		if d.Name != w.name || d.Kind != w.kind || d.Scope != w.scope || d.Line != w.line {
			t.Errorf("decl %d = %+v, want %+v", i, d, w)
		}
	}
	if decls[2].Storage != "static" || decls[3].Storage != "extern" {
		t.Errorf("storage classes not detected: %+v %+v", decls[2], decls[3])
	}
}

func TestParseIRGlobals(t *testing.T) {
	ir := "@g = dso_local global i32 5, align 4\n" +
		"define dso_local i32 @main() #0 {\n" +
		"declare i32 @printf(ptr noundef, ...) #1\n" +
		"  %1 = alloca i32\n"
	gs := ParseIRGlobals(ir)
	if len(gs) != 3 || gs[0].Name != "g" || gs[1].Kind != "define" || gs[2].Kind != "declare" || gs[2].Name != "printf" {
		t.Fatalf("unexpected globals: %+v", gs)
	}
}

func TestParseStage(t *testing.T) {
	if id, err := ParseStage(" Raw-Tokens "); err != nil || id != RawTokens {
		t.Errorf("ParseStage = %v, %v", id, err)
	}
	if _, err := ParseStage("nope"); err == nil {
		t.Error("expected error for unknown stage")
	}
}
