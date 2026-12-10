// Package scheduler owns periodic job timing and cancellation.
package scheduler

import (
	"context"
	"fmt"
	"runtime/debug"
	"sync"
	"time"
)

type JobFunc func(context.Context) error

type Scheduler struct {
	mu      sync.RWMutex
	jobs    []job
	OnError func(name string, err error)
	OnPanic func(name string, recovered any, stack []byte)
}

type job struct {
	name     string
	interval time.Duration
	run      JobFunc
}

func New() *Scheduler { return &Scheduler{} }

func (s *Scheduler) Register(name string, interval time.Duration, run JobFunc) {
	if s == nil || run == nil || interval <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs = append(s.jobs, job{name: name, interval: interval, run: run})
}

func (s *Scheduler) RunOnce(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	jobs := append([]job(nil), s.jobs...)
	s.mu.RUnlock()
	for _, item := range jobs {
		if err := item.run(ctx); err != nil {
			return fmt.Errorf("run job %s: %w", item.name, err)
		}
	}
	return nil
}

func (s *Scheduler) Start(ctx context.Context) {
	if s == nil {
		return
	}
	s.mu.RLock()
	jobs := append([]job(nil), s.jobs...)
	s.mu.RUnlock()
	for _, item := range jobs {
		go s.runPeriodically(ctx, item)
	}
}

func (s *Scheduler) executeJob(ctx context.Context, item job) {
	defer func() {
		if recovered := recover(); recovered != nil && s.OnPanic != nil {
			s.OnPanic(item.name, recovered, debug.Stack())
		}
	}()
	if err := item.run(ctx); err != nil && ctx.Err() == nil && s.OnError != nil {
		s.OnError(item.name, err)
	}
}

func (s *Scheduler) runPeriodically(ctx context.Context, item job) {
	s.executeJob(ctx, item)
	ticker := time.NewTicker(item.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.executeJob(ctx, item)
		}
	}
}
