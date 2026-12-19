package compose

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRenderProgressAndDiagnostics(t *testing.T) {
	var values []int
	binary := filepath.Join(t.TempDir(), "render")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nprintf 'out_time_us=0\nout_time_us=N/A\nout_time_us=1000000\nout_time_us=3000000\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	err := runRender(context.Background(), binary, nil, 2000, Request{Progress: func(percent int) { values = append(values, percent) }})
	if err != nil {
		t.Fatal(err)
	}
	tail := diagnosticTail("discard\nInvalid argument /tmp/input\nhttps://example/?token=value\nCookie: hidden\npassword=test\nConversion failed")
	if len(tail) != 5 || tail[0] != "Invalid argument" || strings.ContainsAny(strings.Join(tail, ""), "/=:?") {
		t.Fatal(tail)
	}
	if !reflect.DeepEqual(values, []int{20, 52, 85}) {
		t.Fatal(values)
	}
}
