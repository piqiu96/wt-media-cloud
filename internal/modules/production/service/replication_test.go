package service

import (
	"context"
	"fmt"
	"slices"

	"errors"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"testing"

	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
)

func TestReplicationSettingsUseTargetPlatformAndExactCopies(t *testing.T) {
	groups := []model.ComposeOutputSetting{
		{Key: "mixed", Name: "Mixed", Platforms: []string{"bilibili", "baidu"}, Copies: 2, Params: map[string]any{"preset": "mixed"}},
		{Key: "other", Name: "Other", Platforms: []string{"bilibili"}, Copies: 5, Params: map[string]any{}},
		{Key: "baidu", Name: "Baidu", Platforms: []string{"baidu"}, Copies: 1, Params: map[string]any{"preset": "baidu"}},
	}
	out, err := replicationSettings(groups, "baidu", 47)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	presets := map[any]bool{}
	keys := map[string]bool{}
	for _, group := range out {
		if len(group.Platforms) != 1 || group.Platforms[0] != "baidu" || group.Copies > 20 || keys[group.Key] {
			t.Fatalf("unexpected output setting: %+v", group)
		}
		keys[group.Key] = true
		presets[group.Params["preset"]] = true
		count += group.Copies
	}
	if count != 47 || len(presets) != 2 || !presets["mixed"] || !presets["baidu"] || groups[0].Copies != 2 || len(groups[0].Platforms) != 2 {
		t.Fatalf("count=%d presets=%v groups=%v", count, presets, groups)
	}
	if _, err := replicationSettings(groups, "xiaohongshu", 1); !errors.Is(err, ErrComposeTaskInvalid) {
		t.Fatalf("incompatible strategy: %v", err)
	}
}

func TestReplicationSettingsKeepMaximumCopiesWithinGroupLimit(t *testing.T) {
	groups := make([]model.ComposeOutputSetting, 20)
	for i := range groups {
		groups[i] = model.ComposeOutputSetting{Key: fmt.Sprintf("setting_%d", i), Name: "Cut", Platforms: []string{"baidu"}, Copies: 1, Params: map[string]any{}}
	}
	groups[0].Copies = 20
	out, err := replicationSettings(groups, "baidu", MaxReplicationCopies)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.NormalizeComposeOutputSettings(out); err != nil {
		t.Fatal(err)
	}
	var count int
	for _, group := range out {
		count += group.Copies
	}
	if count != MaxReplicationCopies {
		t.Fatalf("count = %d", count)
	}
}

func TestReplicationMaterialUsesReadyObjectAndRefetchesMissingOriginal(t *testing.T) {
	teamID := identity.TeamID(7)
	categoryID := identity.CategoryID(3)
	actor := identity.PublicUser{ID: 9, TeamID: &teamID, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{categoryID}}
	size := int64(2)
	store := &memoryStore{found: true, material: model.Material{ID: 42, TeamID: teamID, CategoryID: &categoryID,
		Status: model.MaterialAvailable, VideoStatus: model.VideoReady, Platform: "douyin", PlatformContentID: "123", SourceObjectKey: "original", VideoSizeBytes: &size, VideoSHA256: "sha"}}
	links := &stubLinks{}
	transfers := &stubTransfers{}
	s := NewService(store, transfers, links)
	ctx := context.Background()
	run := func(refetch bool, mark func(model.Material, model.VideoStatus) (bool, error)) (ReplicationMaterial, error) {
		return s.resolveReplicationMaterial(ctx, actor, teamID, categoryID, 42, refetch, mark)
	}
	if ready, err := run(true, nil); err != nil || ready.Status != ReplicationMaterialReady || transfers.prepareCount != 0 {
		t.Fatalf("existing video: %+v, %v, queues=%d", ready, err, transfers.prepareCount)
	}
	links.missing = map[string]bool{"original": true}
	if expired, err := run(false, nil); err != nil || expired.Status != ReplicationMaterialUnavailable || expired.MaterialID != 42 {
		t.Fatalf("expired video: %+v, %v", expired, err)
	}
	var states []model.VideoStatus
	mark := func(observed model.Material, next model.VideoStatus) (bool, error) {
		if observed.VideoStatus != store.material.VideoStatus {
			t.Fatalf("stale mark: %+v", observed)
		}
		store.material.VideoStatus = next
		states = append(states, next)
		return true, nil
	}
	if preparing, err := run(true, mark); err != nil || preparing.Status != ReplicationMaterialPreparing || transfers.prepareCount != 1 || transfers.prepare.AssetID != 42 || transfers.prepare.RequestedBy != actor.ID {
		t.Fatalf("refetch: %+v, %v, queue=%+v", preparing, err, transfers.prepare)
	}
	if !slices.Equal(states, []model.VideoStatus{model.VideoNotDownloaded, model.VideoDownloading}) {
		t.Fatalf("projection changes = %v", states)
	}
	store.material.VideoStatus = model.VideoFailed
	store.material.VideoError = "源视频已下架"
	if failed, err := run(false, nil); err != nil || failed.Status != ReplicationMaterialFailed || failed.ErrorMessage == "" || transfers.prepareCount != 1 {
		t.Fatalf("failure polling: %+v, %v, queues=%d", failed, err, transfers.prepareCount)
	}
	if _, err := s.resolveReplicationMaterial(ctx, actor, 8, categoryID, 42, true, nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("foreign scope: %v", err)
	}
}
