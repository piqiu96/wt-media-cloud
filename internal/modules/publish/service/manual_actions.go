package service

import (
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

func canManualPublish(actor identity.PublicUser, task model.Task) bool {
	return task.ManualPublishReady && ownsPublication(actor, task) && platformEnabled(task.Platform)
}

func decorateStandaloneManualActions(actor identity.PublicUser, task *model.Task) {
	if task.Status == model.StatusScheduled {
		actions := []string{}
		if task.ScheduledResolveReady {
			actions = append(actions, "resolve")
		}
		task.AllowedActions = &actions
		return
	}
	if task.Status == model.StatusFailed && task.FailedAttemptUnsafe {
		task.AllowedActions = &[]string{}
		return
	}
	if task.ManualAttempt {
		actions := []string{}
		if task.Status == model.StatusAwaitingHuman && ownsPublication(actor, *task) {
			actions = append(actions, "resume")
			if task.CanCancel {
				actions = append(actions, "cancel")
			}
		}
		if task.ManualResolveReady && ownsPublication(actor, *task) {
			actions = append(actions, "resolve")
		}
		task.AllowedActions = &actions
		return
	}
	if !canManualPublish(actor, *task) {
		return
	}
	actions := []string{"manual_publish"}
	switch task.Status {
	case model.StatusPending:
		if task.CurrentAttemptID == nil && task.AuthorizedAt == nil {
			actions = append(actions, "edit", "start")
		}
	case model.StatusFailed:
		if task.CanEditFailed {
			actions = append(actions, "edit")
		}
		actions = append(actions, "retry", "copy")
		if task.CurrentAttemptID != nil {
			actions = append(actions, "abandon")
		}
	}
	if task.CanCancel {
		actions = append(actions, "cancel")
	}
	task.AllowedActions = &actions
}
