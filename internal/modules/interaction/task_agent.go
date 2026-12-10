package interaction

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/localagent"
	publish "github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type taskClaim struct {
	platformTarget
	TaskID              uint64       `json:"task_id,string"`
	ItemID              uint64       `json:"item_id,string"`
	LeaseToken          string       `json:"lease_token"`
	IntervalSeconds     uint         `json:"interval_seconds"`
	StepIntervalSeconds uint         `json:"step_interval_seconds"`
	Actions             []Action     `json:"actions"`
	StepResults         []StepResult `json:"step_results"`
}

func effectiveStepInterval(task Task, item TaskItem) uint {
	if item.StepIntervalSeconds != nil {
		return *item.StepIntervalSeconds
	}
	return task.StepIntervalSeconds
}

type taskReport struct {
	LeaseToken     string       `json:"lease_token"`
	Status         string       `json:"status"`
	StepResults    []StepResult `json:"step_results"`
	FailureCode    string       `json:"failure_code,omitempty"`
	FailureMessage string       `json:"failure_message,omitempty"`
	SceneClosed    bool         `json:"scene_closed"`
}

type claimOptions struct {
	SupportedPlatforms []string `json:"supported_platforms"`
	RequestKey         string   `json:"request_key"`
	SettleUnreceived   bool     `json:"settle_unreceived"`
}

func parseClaimOptions(c *app.RequestContext) (claimOptions, error) {
	var in claimOptions
	if err := decodeInteraction(c, &in); err != nil || !validLease(in.RequestKey) {
		return in, ErrInteractionInvalid
	}
	if in.SettleUnreceived && in.SupportedPlatforms != nil {
		return in, ErrInteractionInvalid
	}
	if in.SupportedPlatforms == nil {
		in.SupportedPlatforms = []string{"baidu", "bilibili"}
	}
	if len(in.SupportedPlatforms) > 2 || len(in.SupportedPlatforms) == 2 && in.SupportedPlatforms[0] == in.SupportedPlatforms[1] {
		return in, ErrInteractionInvalid
	}
	for _, platform := range in.SupportedPlatforms {
		if !commentPlatformSupported(platform) {
			return in, ErrInteractionInvalid
		}
	}
	enabled := config.Get().SConf.Interaction.EnabledPlatforms
	in.SupportedPlatforms = slices.DeleteFunc(in.SupportedPlatforms, func(platform string) bool { return !slices.Contains(enabled, platform) })
	return in, nil
}

func handleAgentClaim(c *app.RequestContext, kind string, claim func(*gorm.DB, identity.PublicUser, string, []string, time.Time) (any, uint64, string, error)) {
	auth, _ := localagent.AgentAuthFrom(c)
	in, err := parseClaimOptions(c)
	if err != nil {
		respondInteraction(c, nil, err)
		return
	}
	if !in.SettleUnreceived {
		var failure *localagent.SessionFailure
		auth, failure, err = localagent.CheckDesktopSession(auth.Claims)
		if err != nil {
			respondInteraction(c, nil, err)
			return
		}
		if failure != nil {
			writeInteractionSessionFailure(c, failure)
			return
		}
	}
	if !in.SettleUnreceived && len(in.SupportedPlatforms) == 0 {
		respondInteraction(c, nil, nil)
		return
	}
	now := time.Now().UTC()
	result, err := claimWithReceipt(database.DB(), auth, kind, in, now, func(tx *gorm.DB) (any, uint64, string, error) {
		return claim(tx, auth.User, auth.Session.ID, in.SupportedPlatforms, now)
	})
	respondInteraction(c, result, err)
}

func RegisterAgentRoutes(h *server.Hertz) {
	h.POST("/api/v1/cloud-agent/interaction-task/claim", localagent.RequireAgent(localagent.ReportSafeMode), claimTaskHandler)
	h.POST("/api/v1/cloud-agent/interaction-task/:id/items/:item_id/open", localagent.RequireAgent(localagent.StrictMode), agentOpenScene(true))
	h.POST("/api/v1/cloud-agent/comment-sync/:id/open", localagent.RequireAgent(localagent.StrictMode), agentOpenScene(false))
	h.POST("/api/v1/cloud-agent/interaction-task/:id/items/:item_id/report", localagent.RequireAgent(localagent.ReportSafeMode), reportTaskHandler)
	h.POST("/api/v1/cloud-agent/comment-sync/claim", localagent.RequireAgent(localagent.ReportSafeMode), claimSyncHandler)
	h.POST("/api/v1/cloud-agent/comment-sync/:work_id/report", localagent.RequireAgent(localagent.ReportSafeMode), reportSyncHandler)
}

func claimTaskHandler(_ context.Context, c *app.RequestContext) {
	handleAgentClaim(c, claimTaskKind, func(tx *gorm.DB, actor identity.PublicUser, session string, platforms []string, now time.Time) (any, uint64, string, error) {
		value, err := claimTask(tx, actor, session, platforms, now)
		if err != nil || value == nil {
			return nil, 0, "", err
		}
		return value, value.ItemID, value.LeaseToken, nil
	})
}

func reportTaskHandler(_ context.Context, c *app.RequestContext) {
	auth, _ := localagent.AgentAuthFrom(c)
	id, err := parseInteractionID(c.Param("id"))
	itemID, itemErr := parseInteractionID(c.Param("item_id"))
	var in taskReport
	if err != nil || itemErr != nil || decodeInteraction(c, &in) != nil {
		respondInteraction(c, nil, ErrInteractionInvalid)
		return
	}
	var actor identity.PublicUser
	if (in.Status == statusCompleted || in.Status == statusRunning) && !in.SceneClosed {
		current, failure, authErr := localagent.CheckDesktopSession(auth.Claims)
		if authErr == nil && failure == nil {
			actor = current.User
		}
	}
	result, err := reportTask(database.DB(), auth.Claims.UserID, id, itemID, in, actor, time.Now().UTC(), auth.Claims.SessionID, config.Get().SConf.Interaction.EnabledPlatforms)
	respondAgentReport(c, result, err)
}

func claimTask(db *gorm.DB, actor identity.PublicUser, session string, platforms []string, now time.Time) (*taskClaim, error) {
	if !canExecute(actor) || session == "" || len(platforms) == 0 {
		return nil, nil
	}
	const claimLimit = 100
	var candidates []struct {
		ID, TaskID uint64
	}
	err := db.Table("interaction_task_item i").Select("i.id,i.task_id").Joins("JOIN interaction_task t ON t.id=i.task_id").
		Where(`t.operator_id=? AND t.team_id=? AND t.platform IN ? AND
		t.status IN ('queued','awaiting_human') AND i.status='queued' AND (i.not_before IS NULL OR i.not_before<=?)`, actor.ID, *actor.TeamID, platforms, now).
		Order("i.not_before,i.task_id,i.item_order").Limit(claimLimit).Find(&candidates).Error
	if err != nil {
		return nil, err
	}
	for _, candidate := range candidates {
		var result *taskClaim
		err = db.Transaction(func(tx *gorm.DB) error {
			var task Task
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND operator_id=? AND team_id=?", candidate.TaskID, actor.ID, *actor.TeamID).Take(&task).Error; err != nil {
				return wrapState(err)
			}
			var item TaskItem
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND task_id=?", candidate.ID, task.ID).Take(&item).Error; err != nil {
				return wrapState(err)
			}
			if !slices.Contains(platforms, task.Platform) || item.Status != statusQueued {
				return ErrInteractionBusy
			}
			if task.Status != statusQueued && task.Status != statusHuman || item.NotBefore != nil && item.NotBefore.After(now) {
				return ErrInteractionBusy
			}
			target, err := resolveTarget(tx, actor, item.WorkID)
			if err != nil {
				return err
			}
			if target.Platform != task.Platform || target.MediaAccountID != item.MediaAccountID || target.PlatformAccountUID != item.PlatformAccountUID {
				return ErrInteractionBusy
			}
			use, err := takeProfile(tx, target, "interaction", now)
			if err != nil {
				return err
			}
			lease, err := newLease()
			if err != nil {
				return err
			}
			if err := tx.Model(&item).Updates(map[string]any{"status": statusRunning, "profile_use_id": use, "agent_session_id": session,
				"lease_token": lease, "report_hash": nil, "successor_item_id": nil, "attempt_count": item.AttemptCount + 1, "not_before": nil}).Error; err != nil {
				return err
			}
			if err := tx.Model(&task).Updates(map[string]any{"status": statusRunning, "started_at": gorm.Expr("COALESCE(started_at, ?)", now), "revision": task.Revision + 1, "updated_at": now}).Error; err != nil {
				return err
			}
			result = &taskClaim{target, task.ID, item.ID, lease, task.IntervalSeconds, effectiveStepInterval(task, item), item.Actions, item.StepResults}
			return nil
		})
		if errors.Is(err, ErrInteractionBusy) || errors.Is(err, ErrInteractionNotFound) {
			continue
		}
		if err != nil || result != nil {
			return result, err
		}
	}
	if len(candidates) == claimLimit {
		// 整页均不可领取时延后已检查的明细，下一次轮询可以推进到其余明细。
		ids := make([]uint64, 0, len(candidates))
		for _, candidate := range candidates {
			ids = append(ids, candidate.ID)
		}
		return nil, db.Model(&TaskItem{}).Where("id IN ? AND status=? AND (not_before IS NULL OR not_before<=?)", ids, statusQueued, now).
			UpdateColumn("not_before", now.Add(30*time.Second)).Error
	}
	return nil, nil
}

func validateTaskReport(item TaskItem, in taskReport) error {
	if !slices.Contains([]string{statusRunning, statusCompleted, statusHuman, statusFailed, statusUncertain}, in.Status) ||
		in.Status == statusRunning && in.SceneClosed || len(in.StepResults) > len(item.Actions) || len(in.FailureCode) > 64 || utf8.RuneCountInString(in.FailureMessage) > 500 {
		return ErrInteractionInvalid
	}
	results := map[int]StepResult{}
	for index, step := range in.StepResults {
		if step.Step != index+1 || !slices.Contains([]string{statusCompleted, statusFailed, statusUncertain}, step.Status) ||
			step.Status != statusCompleted && (index+1 != len(in.StepResults) || step.PlatformCommentID != "") ||
			step.Status == statusCompleted && (producesComment(item.Actions[index].Action) && !validPlatformID(step.PlatformCommentID) || !producesComment(item.Actions[index].Action) && step.PlatformCommentID != "" || step.ErrorCode != "" || step.ErrorMessage != "") ||
			len(step.ErrorCode) > 64 || utf8.RuneCountInString(step.ErrorMessage) > 500 {
			return ErrInteractionInvalid
		}
		results[step.Step] = step
	}
	if in.Status == statusCompleted && (len(in.StepResults) != len(item.Actions) || results[len(item.Actions)].Status != statusCompleted) {
		return ErrInteractionInvalid
	}
	for _, prior := range item.StepResults {
		if prior.Status != statusCompleted {
			continue
		}
		next := results[prior.Step]
		if next.Status != statusCompleted || next.PlatformCommentID != prior.PlatformCommentID {
			return ErrInteractionConflict
		}
	}
	return nil
}

type taskReportAck struct {
	Accepted   bool       `json:"accepted"`
	Next       *taskClaim `json:"next,omitempty"`
	CanExecute *bool      `json:"can_execute,omitempty"`
}

func reportTask(db *gorm.DB, owner int64, id, itemID uint64, in taskReport, actor identity.PublicUser, now time.Time, sessionID string, enabledPlatforms []string) (taskReportAck, error) {
	ack := taskReportAck{Accepted: true}
	if !validLease(in.LeaseToken) || in.StepResults == nil {
		return ack, ErrInteractionInvalid
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		var task Task
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&task, "id=? AND operator_id=?", id, owner).Error; err != nil {
			return wrapState(err)
		}
		var item TaskItem
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&item, "id=? AND task_id=?", itemID, id).Error; err != nil {
			return wrapState(err)
		}
		if item.LeaseToken == nil || *item.LeaseToken != in.LeaseToken {
			return ErrInteractionLeaseStale
		}
		sameSession := item.AgentSessionID != nil && *item.AgentSessionID == sessionID
		platformEnabled := slices.Contains(enabledPlatforms, task.Platform)
		if in.Status == statusRunning {
			allowed := sameSession && platformEnabled && canExecute(actor) && actor.ID == task.OperatorID && *actor.TeamID == task.TeamID
			if allowed {
				target, err := resolveTarget(tx, actor, item.WorkID)
				if err != nil && !errors.Is(err, ErrInteractionBusy) && !errors.Is(err, ErrInteractionNotFound) {
					return err
				}
				allowed = err == nil && item.ProfileUseID != nil && target.MediaAccountID == item.MediaAccountID && target.PlatformAccountUID == item.PlatformAccountUID
				if allowed {
					var holds int64
					if err := tx.Table("publication_profile_use").Where("id=? AND released_at IS NULL AND interaction_opened_at IS NOT NULL AND bit_main_user_id=? AND bit_profile_id=?", *item.ProfileUseID, target.BitMainUserID, target.BitProfileID).Count(&holds).Error; err != nil {
						return err
					}
					allowed = holds == 1
				}
			}
			ack.CanExecute = &allowed
		}
		closed := in.SceneClosed
		in.SceneClosed = false
		hash := hashValue(in)
		identical := item.ReportHash != nil && *item.ReportHash == hash
		in.SceneClosed = closed
		if item.SuccessorItemID != nil {
			if !identical {
				return ErrInteractionConflict
			}
			var err error
			if !closed && (!sameSession || !platformEnabled) {
				return nil
			}
			ack.Next, err = recoverHandoff(tx, actor, task, item, closed, now)
			return err
		}
		if item.ProfileUseID == nil {
			if identical {
				return nil
			}
			return ErrInteractionConflict
		}
		resumesHuman := item.Status == statusHuman && in.Status == statusRunning && ack.CanExecute != nil && *ack.CanExecute
		if item.Status == statusHuman && in.Status == statusRunning && !resumesHuman {
			return nil
		}
		if item.Status != statusRunning && !identical && !resumesHuman {
			return ErrInteractionConflict
		}
		if err := validateTaskReport(item, in); err != nil {
			return err
		}
		if identical && !closed {
			return nil
		}
		updates := map[string]any{"status": in.Status, "report_hash": hash, "step_results_json": jsonColumn(in.StepResults), "failure_code": in.FailureCode, "failure_message": in.FailureMessage}
		if closed {
			if err := publish.CloseInteractionProfile(tx, *item.ProfileUseID, now); err != nil {
				return err
			}
			updates["profile_use_id"] = nil
			updates["finished_at"] = now
			if err := deferQueuedItems(tx, task, now); err != nil {
				return err
			}
		} else if in.Status == statusCompleted && sameSession && platformEnabled && canExecute(actor) {
			var err error
			ack.Next, err = grantHandoff(tx, actor, task, item, now)
			if err != nil {
				return err
			}
			if ack.Next != nil {
				updates["successor_item_id"] = ack.Next.ItemID
				updates["profile_use_id"] = nil
				updates["finished_at"] = now
			}
		}
		if !identical {
			if err := projectInteractionSteps(tx, item, in.StepResults, now); err != nil {
				return err
			}
			if in.Status != statusRunning {
				if err := auditInteraction(tx, task.OperatorID, "result", id, itemID, in.Status, now); err != nil {
					return err
				}
			}
		}
		if err := tx.Model(&item).Updates(updates).Error; err != nil {
			return err
		}
		if closed || ack.Next != nil || in.Status == statusHuman || resumesHuman {
			return summarizeTask(tx, task, now)
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	return ack, err
}

func deferQueuedItems(tx *gorm.DB, task Task, now time.Time) error {
	next := now.Add(time.Duration(task.IntervalSeconds) * time.Second)
	return tx.Model(&TaskItem{}).Where("task_id=? AND status=?", task.ID, statusQueued).Update("not_before", next).Error
}

func grantHandoff(tx *gorm.DB, actor identity.PublicUser, task Task, prior TaskItem, now time.Time) (*taskClaim, error) {
	if actor.ID != task.OperatorID || actor.TeamID == nil || *actor.TeamID != task.TeamID || prior.AgentSessionID == nil {
		return nil, nil
	}
	var item TaskItem
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("task_id=? AND status=? AND item_order>?", task.ID, statusQueued, prior.ItemOrder).Order("item_order").Take(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if item.MediaAccountID != prior.MediaAccountID || item.PlatformAccountUID != prior.PlatformAccountUID {
		return nil, nil
	}
	target, err := resolveTarget(tx, actor, item.WorkID)
	if errors.Is(err, ErrInteractionNotFound) || errors.Is(err, ErrInteractionBusy) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if target.MediaAccountID != item.MediaAccountID || target.PlatformAccountUID != item.PlatformAccountUID || target.Platform != task.Platform {
		return nil, nil
	}
	available, err := publish.CanRetainInteractionProfile(tx, *prior.ProfileUseID, target.BitMainUserID, target.BitProfileID, now)
	if err != nil || !available {
		return nil, err
	}
	key, err := newLease()
	if err != nil {
		return nil, err
	}
	err = tx.Model(&item).Updates(map[string]any{"status": statusRunning, "profile_use_id": *prior.ProfileUseID, "agent_session_id": *prior.AgentSessionID,
		"lease_token": key, "report_hash": nil, "successor_item_id": nil, "attempt_count": item.AttemptCount + 1, "not_before": nil}).Error
	if err != nil {
		return nil, err
	}
	return &taskClaim{target, task.ID, item.ID, key, task.IntervalSeconds, effectiveStepInterval(task, item), item.Actions, item.StepResults}, nil
}

func recoverHandoff(tx *gorm.DB, actor identity.PublicUser, task Task, prior TaskItem, closed bool, now time.Time) (*taskClaim, error) {
	var next TaskItem
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&next, "id=? AND task_id=?", *prior.SuccessorItemID, task.ID).Error; err != nil {
		return nil, err
	}
	// 后继收到的第一条 running 是执行栅栏。收到前可以安全撤销丢失的交接。
	if next.ProfileUseID == nil || next.Status != statusRunning {
		return nil, nil
	}
	if closed {
		if next.ReportHash != nil {
			return nil, ErrInteractionConflict
		}
		if err := publish.CloseInteractionProfile(tx, *next.ProfileUseID, now); err != nil {
			return nil, err
		}
		if err := tx.Model(&next).Updates(map[string]any{"status": statusQueued, "profile_use_id": nil, "lease_token": nil, "agent_session_id": nil}).Error; err != nil {
			return nil, err
		}
		if err := tx.Model(&prior).Update("successor_item_id", nil).Error; err != nil {
			return nil, err
		}
		if err := deferQueuedItems(tx, task, now); err != nil {
			return nil, err
		}
		return nil, summarizeTask(tx, task, now)
	}
	if !canExecute(actor) || actor.ID != task.OperatorID || next.LeaseToken == nil {
		return nil, nil
	}
	target, err := resolveTarget(tx, actor, next.WorkID)
	if errors.Is(err, ErrInteractionBusy) || errors.Is(err, ErrInteractionNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var matches int64
	if err := tx.Table("publication_profile_use").Where("id=? AND released_at IS NULL AND bit_main_user_id=? AND bit_profile_id=?", *next.ProfileUseID, target.BitMainUserID, target.BitProfileID).Count(&matches).Error; err != nil {
		return nil, err
	}
	if matches != 1 || target.MediaAccountID != next.MediaAccountID || target.PlatformAccountUID != next.PlatformAccountUID {
		return nil, nil
	}
	return &taskClaim{target, task.ID, next.ID, *next.LeaseToken, task.IntervalSeconds, effectiveStepInterval(task, next), next.Actions, next.StepResults}, nil
}
