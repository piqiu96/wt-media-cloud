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
