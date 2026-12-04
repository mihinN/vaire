package clang

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"vaire/internal/proc"
)

func TestPaddedAndMultilineTokens(t *testing.T) {
	out := "identifier   'square'   Loc=<m.c:2:1 <Spelling=<built-in>:3:4>> [StartOfLine] [LeadingSpace]  \n" +
		"unknown '\n'\tLoc=<m.c:1:2>\n" +
		"char_constant   ''x''  [UnClean='x'] Loc=<m.c:3:4>\n" +
		"identifier 'broken' Loc=<incomplete\n" +
		"m.c:4:1: warning: example\n"
	tokens, other := ParseTokens(out)
	want := []Token{
		{"identifier", "square", "StartOfLine LeadingSpace", "m.c:2:1 <Spelling=<built-in>:3:4>"},
		{"unknown", "\n", "", "m.c:1:2"},
		{"char_constant", "'x'", "UnClean='x'", "m.c:3:4"},
	}
	if len(tokens) != len(want) || len(other) != 2 || !strings.Contains(other[0], "broken") || !strings.Contains(other[1], "warning") {
		t.Fatalf("tokens %v, other %v", tokens, other)
	}
	for i := range want {
		if tokens[i] != want[i] {
			t.Errorf("got %+v, want %+v", tokens[i], want[i])
		}
	}
}

func TestBundledExampleTokenTables(t *testing.T) {
	if _, err := exec.LookPath("clang"); err != nil {
		t.Skip("clang unavailable")
	}
	r, err := NewRunner(Config{Source: "../../examples/test.c", WorkDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for stage, spelling := range map[StageID]string{RawTokens: "include", Tokens: "square"} {
		res, err := r.Run(context.Background(), stage)
		if err != nil || len(res.Warnings) != 0 {
			t.Fatalf("%s: %v %v", stage.Info().Key, err, res.Warnings)
		}
		table, _, _ := strings.Cut(res.Output, "Token kinds:")
		found := false
		for _, line := range strings.Split(table, "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 4 && fields[2] == spelling && strings.Contains(line, "test.c:") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing %s token and source location in %s", spelling, stage.Info().Key)
		}
	}
}

func TestTruncatedTokenResult(t *testing.T) {
	res := tokenResult(proc.Result{Stderr: "identifier 'part' Loc=<t.c:1:1>", Truncated: true})
	if !strings.Contains(strings.Join(res.Warnings, " "), "token dump output truncated") || !strings.Contains(res.Output, "1 tokens") {
		t.Fatalf("%+v", res)
	}
}
