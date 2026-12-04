package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vaire/internal/clang"
)

func TestPlainStageDiagnostics(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	src := write("example.c", "")
	cc := write("clang", "#!/bin/sh\necho \"identifier 'broken' Loc=<unfinished\" >&2\n")
	write("readelf", "#!/bin/sh\nif [ \"$2\" = \"$FAIL_QUERY\" ]; then exit 1; fi\necho table-$2\n")
	t.Setenv("PATH", dir)
	r, err := clang.NewRunner(clang.Config{Source: src, Compiler: cc, WorkDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		stage              clang.StageID
		fail               string
		code               int
		output, diagnostic string
	}{
		{clang.RawTokens, "", 0, "identifier 'broken'", "incomplete token table"},
		{clang.Object, "-s", 0, "table--r", "readelf -s failed"},
		{clang.Object, "-h", 1, "Object", "readelf -h"},
	} {
		t.Setenv("FAIL_QUERY", tc.fail)
		var out, diag bytes.Buffer
		code := RunPlain(context.Background(), r, &tc.stage, &out, &diag)
		if code != tc.code || !strings.Contains(out.String(), tc.output) || !strings.Contains(diag.String(), tc.diagnostic) {
			t.Fatalf("code %d, output %q, diagnostic %q", code, out.String(), diag.String())
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, diag bytes.Buffer
	if RunPlain(ctx, r, nil, &out, &diag) == 0 || out.Len() != 0 {
		t.Fatal("canceled session scheduled a stage")
	}
}
