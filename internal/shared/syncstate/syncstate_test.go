package syncstate

import (
	"context"
	"testing"
	"time"
)

func TestJitteredBackgroundNextBounds(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	minDur := 5 * time.Hour
	maxDur := 7 * time.Hour
	for range 50 {
		next := JitteredBackgroundNext(minDur, maxDur, now)
		delta := next.Sub(now)
		if delta < minDur || delta > maxDur {
			t.Fatalf("delta %v out of [%v, %v]", delta, minDur, maxDur)
		}
	}
}

func TestDeterministicIntervalStableAndBounded(t *testing.T) {
	anchor := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	base := 20 * time.Minute
	jitter := 5 * time.Minute
	a := DeterministicInterval(base, jitter, 18, anchor)
	b := DeterministicInterval(base, jitter, 18, anchor)
	if a != b {
		t.Fatalf("expected deterministic interval, got %v vs %v", a, b)
	}
	if a < base-jitter || a > base+jitter {
		t.Fatalf("interval %v out of [%v, %v]", a, base-jitter, base+jitter)
	}
}

func TestIsRiskError(t *testing.T) {
	for _, tc := range []struct {
		code, msg string
		want      bool
	}{
		{"rate_limited", "", true},
		{"PUBLICATION_ACCOUNT_ACTION_REQUIRED", "", true},
		{"", "B站返回 code=603 系统检测到异常行为", true},
		{"", "code=137001 账号封禁中", true},
		{"", "平台要求安全验证", true},
		{"unavailable", "network timeout", false},
	} {
		if got := IsRiskError(tc.code, tc.msg); got != tc.want {
			t.Fatalf("IsRiskError(%q, %q) = %v, want %v", tc.code, tc.msg, got, tc.want)
		}
	}
}

func TestDirectBrokerRoundTrip(t *testing.T) {
	b := &DirectBroker{pending: make(map[string]*pendingDirect)}
	done := make(chan any, 1)
	go func() {
		res, err := b.EnqueueAndWait(context.Background(), DirectRequest{
			Kind:       KindMetrics,
			OperatorID: 3,
			WorkID:     42,
			Platform:   "bilibili",
		}, 2*time.Second)
		if err != nil {
			t.Errorf("EnqueueAndWait err: %v", err)
			return
		}
		done <- res
	}()
	var req *DirectRequest
	for range 50 {
		req = b.Poll(3, KindMetrics, []string{"bilibili"})
		if req != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if req == nil || req.WorkID != 42 {
		t.Fatalf("expected polled request for work 42, got %+v", req)
	}
	if !b.Complete(req.Token, "ok", nil) {
		t.Fatal("expected Complete to match pending token")
	}
	if got := <-done; got != "ok" {
		t.Fatalf("expected ok, got %v", got)
	}
}

func TestShouldSkipPageEnterFailureBackoff(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	future := now.Add(5 * time.Minute)
	past := now.Add(-1 * time.Minute)
	longNext := now.Add(6 * time.Hour)
	syncedOld := now.Add(-2 * time.Hour)

	if !shouldSkipPageEnter(AccountSyncState{Status: StatusIdle, Failures: 1, NextDueAt: &future}, time.Hour, now) {
		t.Fatal("expected failed account within backoff window to be skipped")
	}
	if shouldSkipPageEnter(AccountSyncState{Status: StatusIdle, Failures: 1, NextDueAt: &past}, time.Hour, now) {
		t.Fatal("expected failed account past backoff window to be eligible")
	}
	if shouldSkipPageEnter(AccountSyncState{Status: StatusIdle, Failures: 0, LastSyncedAt: &syncedOld, NextDueAt: &longNext}, time.Hour, now) {
		t.Fatal("expected succeeded account past page-enter TTL to be eligible even before 6h background next_due_at")
	}
}
