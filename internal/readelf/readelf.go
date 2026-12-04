package readelf

import (
	"context"
	"fmt"
	"os/exec"

	"vaire/internal/proc"
)

// Tool is the binutils program we parse.
const Tool = "readelf"

// Analyze runs readelf over path (an object file or executable) and returns
// the parsed Report. Only the header query is fatal; if one of the other
// queries fails, the rest of the report is still returned with a warning.
func Analyze(ctx context.Context, path string) (*Report, error) {
	if _, err := exec.LookPath(Tool); err != nil {
		return nil, fmt.Errorf("%s not found in PATH (install binutils): %w", Tool, err)
	}
	return analyze(ctx, path, func(flag string) (proc.Result, error) {
		return proc.Run(ctx, "", Tool, "-W", flag, path)
	})
}

func analyze(ctx context.Context, path string, query func(string) (proc.Result, error)) (*Report, error) {
	rep := &Report{Path: path}
	for _, part := range []struct {
		flag   string
		output *string
	}{
		{"-h", &rep.Raw.Header}, {"-S", &rep.Raw.Sections}, {"-l", &rep.Raw.Segments},
		{"-s", &rep.Raw.Symbols}, {"-r", &rep.Raw.Relocs},
	} {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		res, err := query(part.flag)
		label := "readelf " + part.flag
		warnings := res.TruncationWarnings(label)
		rep.Warnings = append(rep.Warnings, warnings...)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			failure := fmt.Errorf("%s %s failed: %w: %s", label, path, err, firstLine(res.Stderr))
			if part.flag == "-h" {
				if len(warnings) > 0 {
					return nil, fmt.Errorf("%w (%s)", failure, warnings[0])
				}
				return nil, failure
			}
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s failed: %v %s", label, err, firstLine(res.Stderr)))
			continue
		}
		*part.output = res.Stdout
	}

	rep.Sections = parseSections(rep.Raw.Sections)
	rep.Segments = parseSegments(rep.Raw.Segments)
	rep.Symbols = parseSymbols(rep.Raw.Symbols)
	rep.Relocs = parseRelocs(rep.Raw.Relocs)
	rep.link()
	return rep, nil
}

func firstLine(s string) string {
	for i, c := range s {
		if c == '\n' {
			return s[:i]
		}
	}
	return s
}
