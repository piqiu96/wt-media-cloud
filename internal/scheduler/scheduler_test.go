package scheduler

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRunOnceInvokesRegisteredJobWithContext(t *testing.T) {
	s := New()
	called := false
	s.Register("discovery", time.Minute, func(ctx context.Context) error {
		called = ctx != nil
		return nil
	})
	if err := s.RunOnce(context.Background()); err != nil {
		t.Fatalf("run once: %v", err)
	}
	if !called {
		t.Fatal("registered job was not invoked with a context")
	}
}

func TestExecuteJobReportsErrorsAndRecoversPanics(t *testing.T) {
	s := New()
	var gotErrName string
	var gotErr error
	var gotPanicName string
	var gotPanic any
	s.OnError = func(name string, err error) { gotErrName, gotErr = name, err }
	s.OnPanic = func(name string, recovered any, _ []byte) { gotPanicName, gotPanic = name, recovered }

	sentinel := errors.New("boom")
	s.executeJob(context.Background(), job{name: "failing", run: func(context.Context) error { return sentinel }})
	if gotErrName != "failing" || !errors.Is(gotErr, sentinel) {
		t.Fatalf("expected error callback, got name=%q err=%v", gotErrName, gotErr)
	}
	s.executeJob(context.Background(), job{name: "panicking", run: func(context.Context) error { panic("unexpected nil") }})
	if gotPanicName != "panicking" || gotPanic != "unexpected nil" {
		t.Fatalf("expected panic callback, got name=%q panic=%v", gotPanicName, gotPanic)
	}
}
