package readelf

import (
	"context"
	"strings"
	"testing"

	"vaire/internal/proc"
)

func TestTruncatedQueryRetainsPartialTable(t *testing.T) {
	rep, err := analyze(context.Background(), "sample", func(flag string) (proc.Result, error) {
		if flag == "-S" {
			return proc.Result{Stdout: sectionsOut, Truncated: true}, nil
		}
		return proc.Result{}, nil
	})
	if err != nil || len(rep.Sections) != 5 || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "readelf -S output truncated") {
		t.Fatalf("report %+v, error %v", rep, err)
	}
}
