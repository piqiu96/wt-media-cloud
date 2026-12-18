package compose

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRenderProgressAndDiagnosticTail(t *testing.T) {
	for line, want := range map[string]int{"out_time_us=500000": 52, "out_time_us=-1": 20, "out_time_us=2000000": 85, "out_time_us=N/A": 0, "out_time_ms=1000": 0} {
		got, ok := renderProgress(line, 1000)
		if got != want || ok != (want != 0) {
			t.Errorf("%s: %d %t", line, got, ok)
		}
	}
	if _, ok := renderProgress("out_time_us=123", 0); ok {
		t.Fatal("invalid duration")
	}
	tail := diagnosticTail("discard\nhttps://storage/?token=secret\nPermission denied: /tmp/private\n/home/private\nsecret\nConversion failed")
	if len(tail) != 5 || tail[1] != "Permission denied" || tail[4] != "Conversion failed" || strings.ContainsAny(strings.Join(tail, ""), "/=?") || strings.Contains(strings.Join(tail, ""), "secret") {
		t.Fatal(tail)
	}
}

func TestCancelledRenderDoesNotReportFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "encoder")
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho out_time_us=500000\nexec sleep 5\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	err := runRender(ctx, path, nil, 1000, Request{Progress: func(int) { cancel() }, Failure: func([]string) { t.Error("cancel emitted ffmpeg.failed") }})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
