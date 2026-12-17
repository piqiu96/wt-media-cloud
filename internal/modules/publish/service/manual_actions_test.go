package service

import (
	"slices"
	"testing"
	"time"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

func TestUnifiedNineStateActionProjection(t *testing.T) {
	team := identity.TeamID(7)
	owner := identity.PublicUser{ID: 9, TeamID: &team, Role: identity.RoleOperator, Status: identity.UserStatusEnabled}
	senior := identity.PublicUser{ID: 10, TeamID: &team, Role: identity.RoleSeniorOperator, Status: identity.UserStatusEnabled}
	now := time.Now().UTC()

	// 1. 待执行独立任务
	task := model.Task{OperatorID: 9, Platform: "baidu", Status: model.StatusPending, ManualPublishReady: true, CanCancel: true}
	evaluateTaskActions(owner, nil, &task, now)
	if task.AllowedActions == nil || !slices.Equal(*task.AllowedActions, []string{"cancel", "manual_publish", "edit", "start"}) {
		t.Fatalf("pending standalone actions: %v", task.AllowedActions)
	}

	// 2. 高级运营查看成员任务：给出 disabled_reasons
	evaluateTaskActions(senior, nil, &task, now)
	if slices.Contains(*task.AllowedActions, "start") || task.DisabledReasons["start"] == "" {
		t.Fatalf("senior viewing member task should disable start with reason: actions=%v reasons=%v", task.AllowedActions, task.DisabledReasons)
	}

	// 3. 批次内暂停任务仍允许手动发布，并输出标准化 block_code
	batch := model.Batch{OperatorID: 9, TeamID: 7, ExecutionStatus: model.BatchPaused}
	evaluateTaskActions(owner, &batch, &task, now)
	if !slices.Contains(*task.AllowedActions, "manual_publish") || task.BlockCode != model.CodeQueueBatchPaused {
		t.Fatalf("paused batch task mismatch: actions=%v block=%s", task.AllowedActions, task.BlockCode)
	}

	// 4. 发布失败：支持重试/编辑/手动发布/终止，不含复用
	attemptID := uint64(5)
	failed := model.Task{OperatorID: 9, Platform: "baidu", Status: model.StatusFailed, CurrentAttemptID: &attemptID, CanEditFailed: true, CanCancel: true, ManualPublishReady: true}
	evaluateTaskActions(owner, nil, &failed, now)
	if slices.Contains(*failed.AllowedActions, "copy") || !slices.Contains(*failed.AllowedActions, "cancel") || !slices.Contains(*failed.AllowedActions, "retry") {
		t.Fatalf("failed actions mismatch: %v", failed.AllowedActions)
	}

	// 5. 平台审核中 / 已定时待公开：重新核验（30s 冷却）+ 补录结果 + B站 BV 推导
	aid := "117590282275872"
	past := now.Add(-5 * time.Minute)
	scheduled := model.Task{OperatorID: 9, Platform: "bilibili", Status: model.StatusScheduled, CurrentAttemptID: &attemptID, PlatformSubmissionID: &aid, ScheduledPublishAt: &past}
	evaluateTaskActions(owner, nil, &scheduled, now)
	if !slices.Contains(*scheduled.AllowedActions, "check") || !slices.Contains(*scheduled.AllowedActions, "resolve") {
		t.Fatalf("due scheduled actions mismatch: %v", scheduled.AllowedActions)
	}
	if scheduled.SuggestedWorkURL != "https://www.bilibili.com/video/BV135WM6uE4A" {
		t.Fatalf("suggested work url mismatch: %s", scheduled.SuggestedWorkURL)
	}
	// 30s 冷却期内禁用 check
	recent := now.Add(-10 * time.Second)
	scheduled.ManualCheckRequestedAt = &recent
	evaluateTaskActions(owner, nil, &scheduled, now)
	if slices.Contains(*scheduled.AllowedActions, "check") || scheduled.DisabledReasons["check"] == "" {
		t.Fatalf("cooldown should disable check: actions=%v reasons=%v", scheduled.AllowedActions, scheduled.DisabledReasons)
	}

	// 6. 已终止 / 已发布：独立任务支持复用
	cancelled := model.Task{OperatorID: 9, Platform: "baidu", Status: model.StatusCancelled}
	evaluateTaskActions(owner, nil, &cancelled, now)
	if !slices.Equal(*cancelled.AllowedActions, []string{"copy"}) {
		t.Fatalf("cancelled actions mismatch: %v", cancelled.AllowedActions)
	}
}
