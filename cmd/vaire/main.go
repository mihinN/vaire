// Command vaire is a terminal tool that shows what clang knows at every
// stage of compiling a C file, and what readelf can see in the result.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"

	"vaire/internal/clang"
	"vaire/internal/cli"
	"vaire/internal/ui"
)

const version = "0.1.0"

func main() { os.Exit(run()) }

func run() int {
	opt, err := cli.Parse(os.Args[1:], os.Stderr)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		fmt.Fprintln(os.Stderr, "vaire:", err)
		return 2
	case opt.Version:
		fmt.Println("vaire", version)
		return 0
	}

	runner, err := clang.NewRunner(opt.Clang)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vaire:", err)
		return 1
	}
	defer func() {
		if opt.Keep {
			fmt.Fprintln(os.Stderr, "vaire: artifacts kept in", runner.WorkDir())
			return
		}
		if err := runner.Cleanup(); err != nil {
			fmt.Fprintln(os.Stderr, "vaire: cleanup:", err)
		}
	}()

	if opt.Plain {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return cli.RunPlain(ctx, runner, opt.Stage, os.Stdout, os.Stderr)
	}

	model := ui.New(runner)
	defer model.Close()
	prog := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := prog.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "vaire:", err)
		return 1
	}
	return 0
}
