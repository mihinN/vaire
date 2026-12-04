// Package cli parses the command line and implements the non-interactive
// (--plain) mode. It never touches the terminal UI.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"vaire/internal/clang"
	"vaire/internal/readelf"
)

// Options is the validated result of parsing the command line.
type Options struct {
	Clang   clang.Config
	Plain   bool           // print instead of starting the TUI
	Stage   *clang.StageID // plain mode: only this stage
	Keep    bool           // keep the work dir (object + executable) on exit
	Version bool
}

type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, " ") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

const usage = `vaire - inspect every stage of compiling a C file with clang

Usage:
  vaire [flags] file.c

Flags:
`

// Parse reads args (without the program name). Flags may appear before or
// after the source file. Returns flag.ErrHelp after printing usage for -h.
func Parse(args []string, out io.Writer) (Options, error) {
	var (
		opt              Options
		cflags, ldflags  listFlag
		stageKey         string
		workDir, compile string
	)
	fs := flag.NewFlagSet("vaire", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.Usage = func() {
		fmt.Fprint(out, usage)
		fs.PrintDefaults()
		fmt.Fprint(out, "\nStages for -stage: "+stageKeys()+"\n")
	}
	fs.StringVar(&compile, "cc", "clang", "clang executable to use")
	fs.Var(&cflags, "cflag", "extra compile flag, repeatable (e.g. -cflag=-O2 -cflag=-DDEBUG=1)")
	fs.Var(&ldflags, "ldflag", "extra link flag, repeatable (e.g. -ldflag=-lm)")
	fs.BoolVar(&opt.Plain, "plain", false, "no TUI: run every stage and print the results")
	fs.StringVar(&stageKey, "stage", "", "with -plain: print only this stage")
	fs.BoolVar(&opt.Keep, "keep", false, "keep the work directory (object file, executable)")
	fs.StringVar(&workDir, "workdir", "", "directory for build artifacts (default: private temp dir)")
	fs.BoolVar(&opt.Version, "version", false, "print version and exit")

	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return opt, err
		}
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if opt.Version {
		return opt, nil
	}
	if len(positional) != 1 {
		fs.Usage()
		return opt, errors.New("expected exactly one C source file")
	}
	if stageKey != "" {
		id, err := clang.ParseStage(stageKey)
		if err != nil {
			return opt, err
		}
		opt.Stage, opt.Plain = &id, true
	}

	src := positional[0]
	if ext := strings.ToLower(filepath.Ext(src)); ext != ".c" {
		fmt.Fprintf(out, "note: %q does not end in .c; clang will pick the language from the extension\n", src)
	}
	opt.Clang = clang.Config{
		Compiler: compile,
		Source:   src,
		CFlags:   cflags,
		LDFlags:  ldflags,
		WorkDir:  workDir,
	}
	return opt, nil
}

func stageKeys() string {
	keys := make([]string, len(clang.Stages))
	for i, s := range clang.Stages {
		keys[i] = s.Key
	}
	return strings.Join(keys, ", ")
}

// RunPlain executes the requested stages and writes the results to w.
// It returns the process exit code.
func RunPlain(ctx context.Context, r *clang.Runner, only *clang.StageID, w, errw io.Writer) int {
	exit := 0
	for _, st := range clang.Stages {
		if ctx.Err() != nil {
			fmt.Fprintln(errw, "vaire:", ctx.Err())
			return 1
		}
		if only != nil && st.ID != *only {
			continue
		}
		res, err := r.Run(ctx, st.ID)
		fmt.Fprintf(w, "\n===== %s  (%s)  %s =====\n$ %s\n\n", st.Name, st.Flags, res.Duration.Round(1e6), res.Command)
		fmt.Fprintln(w, strings.TrimRight(res.Output, "\n"))
		for _, warning := range res.Warnings {
			fmt.Fprintf(errw, "vaire: %s warning: %s\n", st.Key, warning)
		}
		if err != nil {
			fmt.Fprintf(errw, "vaire: stage %s failed: %v\n", st.Key, err)
			exit = 1
			continue
		}
		if st.ID.IsELF() && res.Artifact != "" {
			if code := printELF(ctx, res.Artifact, w, errw); code != 0 {
				exit = code
			}
		}
	}
	return exit
}

func printELF(ctx context.Context, path string, w, errw io.Writer) int {
	rep, err := readelf.Analyze(ctx, path)
	if err != nil {
		fmt.Fprintf(errw, "vaire: %v\n", err)
		return 1
	}
	for _, part := range []struct{ title, text string }{
		{"readelf -h", rep.Raw.Header}, {"readelf -S", rep.Raw.Sections}, {"readelf -l", rep.Raw.Segments},
		{"readelf -s", rep.Raw.Symbols}, {"readelf -r", rep.Raw.Relocs},
	} {
		fmt.Fprintf(w, "\n--- %s %s ---\n%s", part.title, filepath.Base(path), part.text)
	}
	for _, warn := range rep.Warnings {
		fmt.Fprintln(errw, "vaire: warning:", warn)
	}
	return 0
}
