package clang

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"vaire/internal/proc"
)

// Config describes one inspection session.
type Config struct {
	Compiler string   // executable name or path; default "clang"
	Source   string   // path to the C file
	CFlags   []string // extra compile flags, passed verbatim (never through a shell)
	LDFlags  []string // extra link flags
	WorkDir  string   // where .o / executable go; empty = private temp dir
}

// Runner executes stages against a single source file. It is safe for
// concurrent use: independent stages may run in parallel, while the object
// file and executable are built at most once, under a lock.
type Runner struct {
	cfg         Config
	srcDir      string // clang runs here so diagnostics show the bare file name
	srcBase     string
	workDir     string
	ownsWorkDir bool

	mu        sync.Mutex
	objResult Result
	exeResult Result
}

// NewRunner validates the compiler and source file and prepares a work dir.
func NewRunner(cfg Config) (*Runner, error) {
	if cfg.Compiler == "" {
		cfg.Compiler = "clang"
	}
	compiler, err := exec.LookPath(cfg.Compiler)
	if err != nil {
		return nil, fmt.Errorf("compiler %q not found in PATH - install clang (e.g. `sudo apt install clang`): %w", cfg.Compiler, err)
	}
	cfg.Compiler = compiler

	abs, err := filepath.Abs(cfg.Source)
	if err != nil {
		return nil, fmt.Errorf("resolve source path: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("source file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("source %s is not a regular file", abs)
	}

	r := &Runner{cfg: cfg, srcDir: filepath.Dir(abs), srcBase: filepath.Base(abs)}
	if cfg.WorkDir != "" {
		if err := os.MkdirAll(cfg.WorkDir, 0o700); err != nil {
			return nil, fmt.Errorf("create work dir: %w", err)
		}
		if r.workDir, err = filepath.Abs(cfg.WorkDir); err != nil {
			return nil, err
		}
	} else {
		if r.workDir, err = os.MkdirTemp("", "vaire-*"); err != nil {
			return nil, fmt.Errorf("create temp dir: %w", err)
		}
		r.ownsWorkDir = true
	}
	return r, nil
}

// Source returns the file name being compiled (without directory).
func (r *Runner) Source() string { return r.srcBase }

// Compiler returns the resolved compiler path.
func (r *Runner) Compiler() string { return r.cfg.Compiler }

// WorkDir returns the directory holding build artifacts.
func (r *Runner) WorkDir() string { return r.workDir }

// Cleanup removes the work dir if (and only if) the runner created it.
func (r *Runner) Cleanup() error {
	if !r.ownsWorkDir {
		return nil
	}
	return os.RemoveAll(r.workDir)
}

func (r *Runner) objPath() string {
	stem := strings.TrimSuffix(r.srcBase, filepath.Ext(r.srcBase))
	return filepath.Join(r.workDir, stem+".o")
}

func (r *Runner) exePath() string {
	return filepath.Join(r.workDir, strings.TrimSuffix(r.srcBase, filepath.Ext(r.srcBase)))
}

// Run executes one stage. The Result is populated even when err != nil
// (Result.Output then holds the compiler's error text).
func (r *Runner) Run(ctx context.Context, id StageID) (Result, error) {
	start := time.Now()
	var (
		res Result
		err error
	)
	switch id {
	case Preprocess:
		res, err = r.captureStdout(ctx, "-E", "-dD")
	case RawTokens:
		res, err = r.captureTokens(ctx, "-Xclang", "-dump-raw-tokens", "-fsyntax-only")
	case Tokens:
		res, err = r.captureTokens(ctx, "-Xclang", "-dump-tokens", "-fsyntax-only")
	case AST:
		res, err = r.captureStdout(ctx, "-Xclang", "-ast-dump", "-fsyntax-only")
	case Symbols:
		res, err = r.symbols(ctx)
	case LLVMIR:
		res, err = r.captureStdout(ctx, "-S", "-emit-llvm", "-o", "-")
	case Assembly:
		res, err = r.captureStdout(ctx, "-S", "-o", "-")
	case Object:
		res, err = r.object(ctx)
	case Executable:
		res, err = r.executable(ctx)
	default:
		err = fmt.Errorf("unknown stage %d", id)
	}
	res.Stage = id
	res.Duration = time.Since(start)
	return res, err
}

// invoke runs the compiler on the source with the user's flags plus extra.
func (r *Runner) invoke(ctx context.Context, extra ...string) (proc.Result, error) {
	args := []string{"-fno-color-diagnostics"}
	args = append(args, r.cfg.CFlags...)
	args = append(args, extra...)
	args = append(args, r.srcBase)
	return proc.Run(ctx, r.srcDir, r.cfg.Compiler, args...)
}

func failure(pr proc.Result, err error) Result {
	text := strings.TrimSpace(pr.Stderr)
	if text == "" {
		text = err.Error()
	}
	return Result{Command: pr.Cmdline, Stderr: pr.Stderr, Output: text, Warnings: pr.TruncationWarnings("compiler")}
}

func withDiagnostics(out, stderr string) string {
	if strings.TrimSpace(stderr) != "" {
		out += "\n--- compiler diagnostics ---\n" + stderr
	}
	return out
}

func (r *Runner) captureStdout(ctx context.Context, extra ...string) (Result, error) {
	pr, err := r.invoke(ctx, extra...)
	if err != nil {
		return failure(pr, err), err
	}
	return Result{
		Command:  pr.Cmdline,
		Stderr:   pr.Stderr,
		Output:   withDiagnostics(pr.Stdout, pr.Stderr),
		Warnings: pr.TruncationWarnings("compiler"),
	}, nil
}

// captureTokens handles -dump-tokens / -dump-raw-tokens, which print to stderr.
func (r *Runner) captureTokens(ctx context.Context, extra ...string) (Result, error) {
	pr, err := r.invoke(ctx, extra...)
	if err != nil {
		return failure(pr, err), err
	}
	return tokenResult(pr), nil
}

func tokenResult(pr proc.Result) Result {
	toks, other := ParseTokens(pr.Stderr)
	warnings := pr.TruncationWarnings("token dump")
	for _, line := range other {
		if tokenStart(line) || strings.Contains(line, "\tLoc=<") {
			warnings = append(warnings, "incomplete token table: unrecognized records appear under other compiler output")
			break
		}
	}
	return Result{Command: pr.Cmdline, Stderr: pr.Stderr, Output: FormatTokens(toks, other), Warnings: warnings}
}

func (r *Runner) symbols(ctx context.Context) (Result, error) {
	ast, err := r.invoke(ctx, "-Xclang", "-ast-dump", "-fsyntax-only")
	if err != nil {
		return failure(ast, err), err
	}
	ir, err := r.invoke(ctx, "-S", "-emit-llvm", "-o", "-")
	if err != nil {
		res := failure(ir, err)
		res.Warnings = append(ast.TruncationWarnings("AST"), res.Warnings...)
		return res, err
	}
	return Result{
		Warnings: append(ast.TruncationWarnings("AST"), ir.TruncationWarnings("LLVM IR")...),
		Command:  ast.Cmdline + "  &&  " + ir.Cmdline,
		Stderr:   ast.Stderr + ir.Stderr,
		Output:   FormatSymbols(ParseASTDecls(ast.Stdout, r.srcBase), ParseIRGlobals(ir.Stdout)),
	}, nil
}

func (r *Runner) object(ctx context.Context) (Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ensureObject(ctx)
}

// ensureObject compiles to an object file once. Caller must hold r.mu.
func (r *Runner) ensureObject(ctx context.Context) (Result, error) {
	if r.objResult.Artifact == "" {
		pr, err := r.invoke(ctx, "-c", "-o", r.objPath())
		if err != nil {
			return failure(pr, err), err
		}
		r.objResult = Result{Artifact: r.objPath(), Command: pr.Cmdline, Stderr: pr.Stderr, Warnings: pr.TruncationWarnings("object compilation")}
	}
	res := r.objResult
	res.Output = describeFile("object file", res.Artifact)
	return res, nil
}

func (r *Runner) executable(ctx context.Context) (Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.exeResult.Artifact == "" {
		obj, err := r.ensureObject(ctx)
		if err != nil {
			return obj, err
		}
		args := []string{"-fno-color-diagnostics", obj.Artifact, "-o", r.exePath()}
		args = append(args, r.cfg.LDFlags...)
		pr, err := proc.Run(ctx, r.workDir, r.cfg.Compiler, args...)
		command := obj.Command + "  &&  " + pr.Cmdline
		warnings := append(pr.TruncationWarnings("linker"), obj.Warnings...)
		if err != nil {
			f := failure(pr, err)
			f.Command, f.Warnings = command, warnings
			return f, err
		}
		r.exeResult = Result{Artifact: r.exePath(), Command: command, Stderr: obj.Stderr + pr.Stderr, Warnings: warnings}
	}
	res := r.exeResult
	res.Output = describeFile("executable", res.Artifact)
	return res, nil
}

func describeFile(what, path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return what + " was not produced"
		}
		return fmt.Sprintf("%s: %v", what, err)
	}
	return fmt.Sprintf("%s: %s (%d bytes)", what, path, fi.Size())
}
