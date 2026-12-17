package service

import (
	"encoding/json"
	"errors"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"strings"
	"testing"
)

type copyFake struct {
	recoveryFake
	original model.OriginalAttemptState
}

func (f *copyFake) OriginalAttempt(task, attempt uint64, user int64) (model.OriginalAttemptState, error) {
	f.reads++
	return f.original, nil
}
func TestCopyOnlyReturnsReusableContentFromAnAllowedOriginalTask(t *testing.T) {
	a := identity.PublicUser{ID: 3, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{4}}
	attempt := uint64(21)
	f := &copyFake{recoveryFake: recoveryFake{task: model.Task{ID: 7, Revision: 9, OperatorID: 3, CategoryID: 4, CompositeOutputID: 42, Platform: "baidu", CurrentAttemptID: &attempt, Content: model.Content{Description: "人工文案", Topics: "#话题", Declaration: "无需声明", Confirmed: true, CoverFileID: 99, PortraitCoverFileID: 100, CoverRender: &model.CoverRender{TemplateID: 4}}, RequestKey: "old-key"}}}
	s := RecoveryService{Repo: f}
	// 发布失败与其他非终态一律不允许复用（失败任务需先终止释放后再复用）。
	for _, status := range []model.Status{model.StatusPending, model.StatusQueued, model.StatusRunning, model.StatusUncertain, model.StatusReviewing, model.StatusScheduled, model.StatusFailed} {
		f.task.Status = status
		if _, err := s.Copy(a, 7, 9); !errors.Is(err, ErrConflict) {
			t.Fatalf("unsafe %s copied: %v", status, err)
		}
	}
	// 已终止：带入原成片与原封面。
	f.task.Status = model.StatusCancelled
	cancelledCopy, err := s.Copy(a, 7, 9)
	if err != nil {
		t.Fatal(err)
	}
	if cancelledCopy.Platform != "baidu" || cancelledCopy.CategoryID != 4 || cancelledCopy.CompositeOutputID != 42 ||
		cancelledCopy.Content.Description != "人工文案" || cancelledCopy.Content.CoverFileID != 99 || cancelledCopy.Content.PortraitCoverFileID != 100 {
		t.Fatalf("cancelled copy mismatch: %+v", cancelledCopy)
	}
	// 已发布：置空原成片与原封面，仅带入文案配置。
	f.task.Status = model.StatusPublished
	pubCopy, err := s.Copy(a, 7, 9)
	if err != nil {
		t.Fatal(err)
	}
	if pubCopy.Platform != "baidu" || pubCopy.CategoryID != 4 || pubCopy.CompositeOutputID != 0 ||
		pubCopy.Content.Description != "人工文案" || pubCopy.Content.CoverFileID != 0 || pubCopy.Content.CoverRender != nil {
		t.Fatalf("published copy should clear output and cover: %+v", pubCopy)
	}
	b, _ := json.Marshal(pubCopy)
	for _, forbidden := range []string{"composite_output_id", "cover_file_id", "cover_render", "confirmed", "request_key", "attempt", "account", "authorized"} {
		if strings.Contains(string(b), forbidden) {
			t.Fatalf("unsafe copied field %s: %s", forbidden, b)
		}
	}
	if _, err := s.Copy(a, 7, 8); !errors.Is(err, ErrConflict) {
		t.Fatal("stale copied", err)
	}
	foreign := a
	foreign.ID = 99
	if _, err := s.Copy(foreign, 7, 9); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign copied", err)
	}
	if f.writes != 0 {
		t.Fatal("copy mutated original")
	}
}
