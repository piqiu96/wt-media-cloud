package service

import (
	"time"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

const manualCheckCooldown = 30 * time.Second

func canManualPublish(actor identity.PublicUser, task model.Task) bool {
	return task.ManualPublishReady && ownsPublication(actor, task) && platformEnabled(task.Platform)
}

func decorateStandaloneManualActions(actor identity.PublicUser, task *model.Task) {
	evaluateTaskActions(actor, nil, task, time.Now().UTC())
}

// evaluateTaskActions 作为前后端唯一的动作评估真相源，统一计算 allowed_actions、disabled_reasons 与 block_code。
func evaluateTaskActions(actor identity.PublicUser, parent *model.Batch, task *model.Task, now time.Time) {
	if task.SuggestedWorkURL == "" {
		task.SuggestedWorkURL = model.SuggestedWorkURL(task.Platform, task.PlatformSubmissionID)
	}
	if task.PreviewURL == "" {
		task.PreviewURL = model.PreviewURL(task.Platform, task.PlatformSubmissionID)
	}

	actions := []string{}
	reasons := map[string]string{}
	owner := ownsPublication(actor, *task)
	stopped := false
	if parent != nil {
		owner = ownsBatch(actor, *parent)
		stopped = parent.PlanPermanentStopped || parent.PlanPositionBlocked || parent.HandedOffAt != nil ||
			parent.StoppedAt != nil || parent.ExecutionStatus == model.BatchEnded ||
			parent.ExecutionStatus == model.BatchCancelled || parent.ExecutionStatus == model.BatchStopping
		if stopped {
			task.CanCancel = false
		}
	}

	// 1. 统一终止（cancel）
	switch task.Status {
	case model.StatusPending, model.StatusQueued:
		if task.CanCancel && !stopped {
			actions = append(actions, "cancel")
		}
	case model.StatusRunning:
		if task.CanCancel && !stopped {
			if owner {
				actions = append(actions, "cancel")
			} else if actor.Role == identity.RoleSeniorOperator {
				reasons["cancel"] = "仅任务所属运营可操作"
			}
		}
	case model.StatusFailed:
		if task.CanCancel && !task.FailedAttemptUnsafe {
			actions = append(actions, "cancel")
		}
	}

	// 2. 手动发布兜底（manual_publish）
	batchAllowsManual := parent == nil || (!stopped && (parent.ExecutionStatus == model.BatchRunning || parent.ExecutionStatus == model.BatchPaused))
	if batchAllowsManual && task.ManualPublishReady && platformEnabled(task.Platform) {
		if owner {
			actions = append(actions, "manual_publish")
		} else if actor.Role == identity.RoleSeniorOperator {
			reasons["manual_publish"] = "仅任务所属运营可操作"
		}
	}

	// 3. 按 9 态分发核心业务动作
	switch task.Status {
	case model.StatusPending:
		if task.CurrentAttemptID == nil && task.AuthorizedAt == nil && !stopped {
			actions = append(actions, "edit")
			if parent == nil {
				if owner {
					actions = append(actions, "start")
				} else if actor.Role == identity.RoleSeniorOperator {
					reasons["start"] = "仅任务所属运营可操作"
				}
			}
		}
	case model.StatusFailed:
		if task.CanEditFailed && !stopped {
			actions = append(actions, "edit")
		}
		batchAllowsRetry := parent == nil || (!stopped && parent.ExecutionStatus == model.BatchRunning &&
			(task.ExecutionGroupNo == nil || parent.ExecutionGroupNo == nil || *task.ExecutionGroupNo != *parent.ExecutionGroupNo || parent.GroupEndedAt != nil))
		if !task.FailedAttemptUnsafe && batchAllowsRetry {
			if owner {
				actions = append(actions, "retry")
			} else if actor.Role == identity.RoleSeniorOperator {
				reasons["retry"] = "仅任务所属运营可操作"
			}
		}
	case model.StatusUncertain:
		if owner {
			actions = append(actions, "resolve")
		} else if actor.Role == identity.RoleSeniorOperator {
			reasons["resolve"] = "仅任务所属运营可操作"
		}
	case model.StatusReviewing:
		actions = append(actions, "resolve")
		evaluateRecheckAction(actor, owner, task, now, &actions, reasons)
	case model.StatusScheduled:
		actions = append(actions, "resolve")
		evaluateRecheckAction(actor, owner, task, now, &actions, reasons)
	case model.StatusPublished, model.StatusCancelled:
		if owner {
			actions = append(actions, "copy")
		}
	}

	// 4. 排队阻塞显性化（pending / queued）
	if task.Status == model.StatusPending || task.Status == model.StatusQueued {
		if parent != nil {
			switch {
			case stopped:
				setServiceTaskBlock(task, model.CodeQueueBatchStopped)
			case parent.ExecutionStatus == model.BatchPaused:
				setServiceTaskBlock(task, model.CodeQueueBatchPaused)
			case task.ExecutionGroupNo == nil:
				setServiceTaskBlock(task, model.CodeQueueBatchWaitingGroup)
			}
		} else if task.BlockCode == "" && task.NotBefore != nil && task.NotBefore.After(now) {
			setServiceTaskBlock(task, model.CodeQueueNotBefore)
		}
	}

	task.AllowedActions = &actions
	if len(reasons) > 0 {
		task.DisabledReasons = reasons
	} else {
		task.DisabledReasons = nil
	}
}

func evaluateRecheckAction(actor identity.PublicUser, owner bool, task *model.Task, now time.Time, actions *[]string, reasons map[string]string) {
	if task.CurrentAttemptID == nil || task.PlatformSubmissionID == nil || *task.PlatformSubmissionID == "" {
		return
	}
	if task.Status == model.StatusScheduled && (task.ScheduledPublishAt == nil || now.Before(*task.ScheduledPublishAt)) {
		reasons["check"] = "未到预约公开时间"
		return
	}
	if !owner {
		if actor.Role == identity.RoleSeniorOperator {
			reasons["check"] = "仅任务所属运营可操作"
		}
		return
	}
	cooldownBase := task.LastManualCheckAt
	if cooldownBase == nil {
		cooldownBase = task.ManualCheckRequestedAt
	}
	if cooldownBase != nil && now.Sub(*cooldownBase) < manualCheckCooldown {
		reasons["check"] = "核验冷却中，请稍后再试"
		return
	}
	*actions = append(*actions, "check")
}

func setServiceTaskBlock(task *model.Task, code string) {
	task.BlockCode = code
	task.ExecutionBlock = &model.TaskExecutionBlock{Code: code, Message: model.BlockCodeMessage(code)}
}
