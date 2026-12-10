package model

import "testing"

func TestReplicationActionTransitions(t *testing.T) {
	for _, tc := range []struct {
		from, action, want string
		valid              bool
	}{
		{ReplicationPending, "start", ReplicationMaterialPreparing, true},
		{ReplicationMaterialFailed, "retry-material", ReplicationMaterialPreparing, true},
		{ReplicationMaterialFailed, "upload-material", ReplicationMaterialPreparing, true},
		{ReplicationComposePartial, "retry-compose", ReplicationComposing, true},
		{ReplicationComposePartial, "degrade-to-publish", ReplicationComposing, true},
		{ReplicationPublishReady, "publish", ReplicationPublishReady, true},
		{ReplicationPublishing, "cancel", "", false},
		{ReplicationCompleted, "start", "", false},
	} {
		if got, ok := ReplicationTransition(tc.from, tc.action); got != tc.want || ok != tc.valid {
			t.Errorf("%s/%s: %s %t", tc.from, tc.action, got, ok)
		}
	}
}

func TestReplicationTerminalStatusPreservesOriginalTarget(t *testing.T) {
	for _, tc := range []struct {
		target, published uint
		want              string
	}{{3, 3, ReplicationCompleted}, {3, 2, ReplicationPartialCompleted}, {3, 0, ReplicationFailed}} {
		if got := ReplicationTerminalStatus(tc.target, tc.published); got != tc.want {
			t.Errorf("%d/%d: %s", tc.published, tc.target, got)
		}
	}
}

func TestMetricsRejectsUnknownPlatform(t *testing.T) {
	if got := MetricsSource("xiaohongshu"); got != "" {
		t.Fatalf("expected empty metrics source for unknown platform, got %q", got)
	}
	if SupportsMetrics("xiaohongshu") {
		t.Fatal("unknown platform should not support metrics")
	}
	v := uint64(100)
	counts := Counts{View: &v, Like: &v, Favorite: &v, Coin: &v, Reply: &v, Danmaku: &v}
	if counts.Valid("xiaohongshu") {
		t.Fatal("unknown platform counts should be rejected")
	}
	if !counts.Valid(PlatformBilibili) || !counts.Valid(PlatformBaidu) {
		t.Fatal("valid counts for baidu/bilibili should be accepted")
	}
}
