// Package proc runs external programs safely: no shell is ever involved,
// output size is bounded, stdin is closed and every run has a timeout.
// Both the clang and readelf packages build on it.
package proc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const (
	// DefaultTimeout bounds every single process run.
	DefaultTimeout = 60 * time.Second
	// MaxOutputBytes bounds how much of stdout / stderr is kept in memory.
	MaxOutputBytes = 64 << 20
)

// Result is the captured outcome of one process run.
type Result struct {
	Cmdline   string // human readable, shell-quoted command line (for display only)
	Stdout    string
	Stderr    string
	ExitCode  int
	Duration  time.Duration
	Truncated bool // stdout or stderr exceeded MaxOutputBytes
}

// TruncationWarnings identifies partial output when combining multiple tool runs.
func (r Result) TruncationWarnings(label string) []string {
	if !r.Truncated {
		return nil
	}
	return []string{fmt.Sprintf("%s output truncated at %d MiB per stream", label, MaxOutputBytes>>20)}
}

// ExitError is returned when the process ran but exited non-zero.
type ExitError struct {
	Cmdline string
	Code    int
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("command exited with status %d", e.Code)
}

// Run executes name with args in dir (empty dir = current directory).
// The Result is always populated, even when err != nil.
func Run(ctx context.Context, dir, name string, args ...string) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, DefaultTimeout)
	defer cancel()

	res := Result{Cmdline: Quote(name, args...)}
	cmd := exec.CommandContext(ctx, name, args...)
	// Clang may spawn a linker or assembler that inherits its output pipes.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = time.Second
	cmd.Dir = dir
	// A stable locale keeps the text we parse (readelf, clang) predictable.
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")

	var stdout, stderr limitedBuffer
	stdout.limit, stderr.limit = MaxOutputBytes, MaxOutputBytes
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	start := time.Now()
	err := cmd.Run()
	res.Duration = time.Since(start)
	res.Stdout, res.Stderr = stdout.buf.String(), stderr.buf.String()
	res.Truncated = stdout.truncated || stderr.truncated

	if err == nil {
		return res, nil
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return res, fmt.Errorf("%s timed out after %s", name, DefaultTimeout)
	}
	if ctx.Err() != nil {
		return res, fmt.Errorf("%s cancelled: %w", name, ctx.Err())
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		res.ExitCode = ee.ExitCode()
		return res, &ExitError{Cmdline: res.Cmdline, Code: res.ExitCode}
	}
	return res, fmt.Errorf("cannot run %s: %w", name, err)
}

// Quote renders a command line for display, quoting arguments that need it.
func Quote(name string, args ...string) string {
	parts := make([]string, 0, len(args)+1)
	for _, p := range append([]string{name}, args...) {
		if p == "" || strings.ContainsAny(p, " \t\n\"'$\\`*?<>|&;()") {
			p = "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, " ")
}

// limitedBuffer keeps at most limit bytes but always reports a full write,
// so the child process never blocks on a full pipe.
type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	room := b.limit - b.buf.Len()
	switch {
	case room <= 0:
		b.truncated = true
	case len(p) > room:
		b.buf.Write(p[:room])
		b.truncated = true
	default:
		b.buf.Write(p)
	}
	return len(p), nil
}
