package repository

import (
	"encoding/json"
	"errors"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"github.com/wt-media/wt-media-cloud/internal/shared/syncstate"
	"gorm.io/gorm"
	"time"
)

func currentAttempt(tx *gorm.DB, task uint64, user int64, attempt uint64) (model.Task, model.Attempt, error) {
	v, e := taskSnapshot(tx, task)
	if e != nil {
		return v, model.Attempt{}, e
	}
	if v.OperatorID != user || v.CurrentAttemptID == nil || *v.CurrentAttemptID != attempt {
		return v, model.Attempt{}, ErrNotFound
	}
	var a model.Attempt
	e = tx.Session(&gorm.Session{}).Where("id=? AND publication_id=? AND executor_user_id=?", attempt, task, user).First(&a).Error
	return v, a, missing(e)
}
func feedback(v model.Task, a model.Attempt) model.ExecutionFeedback {
	reason := ""
	if a.ErrorCode != nil && *a.ErrorCode == model.ExecutionInputChanged {
		reason = *a.ErrorCode
	}
	return model.ExecutionFeedback{SceneParked: a.Status == model.AttemptStatusAwaitingHuman && a.ReliablyParkedAt != nil && a.AutomaticSlot == nil, StopReason: reason, TaskStatus: v.Status, AttemptStatus: a.Status, AttemptID: a.ID, Seq: a.ReportSeq, StopRequested: reason != "" || v.CancelRequestedAt != nil || v.AuthorizedAt == nil || v.Status != model.StatusRunning && v.Status != model.StatusAwaitingHuman, ResultHash: a.ResultHash}
}

type reportStep struct {
	Seq    uint64                `json:"seq"`
	Report model.ExecutionReport `json:"report"`
	At     time.Time             `json:"at"`
}

func verified(a model.Attempt, r model.ExecutionReport) bool {
	return r.PlatformUID == a.Input.PlatformUID && r.BitProfileID == a.Input.BitProfileID && r.VideoSHA256 == a.Input.VideoSHA256 && r.CoverSHA256 == a.Input.CoverSHA256 && r.PortraitCoverSHA256 == a.Input.PortraitCoverSHA256 && r.SpaceCoverSHA256 == a.Input.SpaceCoverSHA256
}
func allowedActivity(stage model.AttemptStage, activity string) bool {
	switch activity {
	case "download_video", "download_cover", "check_account":
		return stage == model.AttemptStagePreparing
	case "upload_video", "fill_form":
		return stage == model.AttemptStageReady
	default:
		return false
	}
}

func (s ExecutionStore) Report(candidate model.Task, user int64, r model.ExecutionReport, currentSession bool, now time.Time) (model.ExecutionFeedback, error) {
	var out model.ExecutionFeedback
	e := currentTransaction(s.DB, func(tx *gorm.DB) error {
		parent, e := lockTaskBatch(tx, candidate)
		if e != nil {
			return e
		}
		if r.Stage != "" {
			if e = lockPublishUse(tx, r.AttemptID); e != nil {
				return e
			}
		}
		if r.SceneParked && (r.Stage != model.AttemptStageAwaitingHuman || !currentSession) {
			return ErrConflict
		}
		if r.Activity != "" && (r.Stage != "" || !currentSession) {
			return ErrConflict
		}
		if r.Stage == "" {
			// Keepalive and advisory activity cannot change task revision or grant submission.
			if r.PlatformUID != "" || r.BitProfileID != "" || r.VideoSHA256 != "" || r.CoverSHA256 != "" || r.PortraitCoverSHA256 != "" || r.SpaceCoverSHA256 != "" {
				return ErrConflict
			}
			v, a, e := currentAttempt(tx, candidate.ID, user, r.AttemptID)
			if e != nil {
				return e
			}
			if r.Seq == 0 || r.Seq < a.ReportSeq || a.ResolvedAt != nil {
				return ErrConflict
			}
			if r.Activity != "" {
				out = parentFeedback(v, a, parent)
				if out.StopRequested {
					return nil
				}
				if a.Status != model.AttemptStatusRunning || !allowedActivity(a.Stage, r.Activity) {
					return ErrConflict
				}
				var steps []reportStep
				if e := json.Unmarshal(a.Steps, &steps); e != nil {
					return e
				}
				if r.Seq == a.ReportSeq {
					if len(steps) == 0 || steps[len(steps)-1].Report != r {
						return ErrConflict
					}
					return nil
				}
				steps = append(steps, reportStep{Seq: r.Seq, Report: r, At: now})
				if e := updateAttempt(tx, a, map[string]any{"report_seq": r.Seq, "heartbeat_at": now, "steps_json": mustJSON(steps)}); e != nil {
					return e
				}
				a.ReportSeq = r.Seq
				out = parentFeedback(v, a, parent)
				return nil
			}
			if a.Status == model.AttemptStatusRunning || a.Status == model.AttemptStatusAwaitingHuman {
				if e := updateAttempt(tx, a, map[string]any{"heartbeat_at": now, "report_seq": r.Seq}); e != nil {
					return e
				}
				a.ReportSeq = r.Seq
			}
			out = parentFeedback(v, a, parent)
			return nil
		}
		if !currentSession && r.Stage != model.AttemptStageAwaitingHuman {
			return ErrConflict
		}
		v, a, e := currentAttempt(tx, candidate.ID, user, r.AttemptID)
		if e != nil {
			return e
		}
		if a.ResolvedAt != nil || a.Status != model.AttemptStatusRunning && a.Status != model.AttemptStatusAwaitingHuman || r.Seq == 0 || r.Seq < a.ReportSeq {
			return ErrConflict
		}
		var steps []reportStep
		if e := json.Unmarshal(a.Steps, &steps); e != nil {
			return e
		}
		if r.Seq == a.ReportSeq {
			if len(steps) == 0 || steps[len(steps)-1].Report != r {
				return ErrConflict
			}
			out = parentFeedback(v, a, parent)
			return nil // An old permission is never returned again.
		}
		switch r.Stage {
		case model.AttemptStagePreparing:
			if a.Stage != model.AttemptStageClaimed && a.Stage != model.AttemptStagePreparing {
				return ErrConflict
			}
		case model.AttemptStageReady:
			if a.Stage != model.AttemptStageClaimed && a.Stage != model.AttemptStagePreparing && a.Stage != model.AttemptStageReady || !verified(a, r) {
				return ErrConflict
			}
		case model.AttemptStageSubmitting:
			if a.Stage != model.AttemptStageReady || !verified(a, r) {
				return ErrConflict
			}
		case model.AttemptStageAwaitingHuman:
			if a.Stage != model.AttemptStageClaimed && a.Stage != model.AttemptStagePreparing && a.Stage != model.AttemptStageReady && a.Stage != model.AttemptStageAwaitingHuman {
				return ErrConflict
			}
			if a.SubmitStartedAt != nil {
				return ErrConflict
			}
		default:
			return ErrConflict
		}
		if r.Stage == model.AttemptStageReady || r.Stage == model.AttemptStageSubmitting || r.Stage == model.AttemptStagePreparing {
			input, err := s.readInput(tx, v)
			if err != nil && !errors.Is(err, ErrInputChanged) {
				return err
			}
			if errors.Is(err, ErrInputChanged) || !sameExecutionInput(input, a.Input) || (a.ErrorCode != nil && *a.ErrorCode == model.ExecutionInputChanged) {
				reason := model.ExecutionInputChanged
				// Preserve the stage and submission barrier. Only the executor
				// can prove no submission and a safely closed browser scene.
				if err := updateTask(tx, v, map[string]any{"updated_at": now}); err != nil {
					return err
				}
				if err := updateAttempt(tx, a, map[string]any{"error_code": reason, "report_seq": r.Seq, "heartbeat_at": now}); err != nil {
					return err
				}
				a.ErrorCode = &reason
				a.ReportSeq = r.Seq
				out = parentFeedback(v, a, parent)
				return nil
			}
		}
		if r.Stage == model.AttemptStageSubmitting && s.RequireAdmission && !stoppedParent(parent) {
			if !a.AdmissionV2 {
				out = parentFeedback(v, a, parent)
				out.StopRequested, out.StopReason = true, "PUBLICATION_AGENT_UPGRADE_REQUIRED"
				return nil
			}
			if e = admissionOpen(tx); e != nil {
				if !errors.Is(e, ErrAdmissionClosed) {
					return e
				}
				out = parentFeedback(v, a, parent)
				out.StopRequested, out.StopReason = true, "PUBLICATION_ADMISSION_CLOSED"
				return nil
			}
		}
		allowed := r.Stage == model.AttemptStageSubmitting && !stoppedParent(parent) && v.Status == model.StatusRunning && v.AuthorizedAt != nil && v.CancelRequestedAt == nil && (v.NotBefore == nil || !v.NotBefore.After(now))
		if allowed {
			if e = requireSafeAttemptHistory(tx, v, a.AttemptNo); e != nil {
				return e
			}
		}
		previousStage := a.Stage
		steps = append(steps, reportStep{Seq: r.Seq, Report: r, At: now})
		a.Stage = r.Stage
		a.ReportSeq = r.Seq
		a.HeartbeatAt = now
		updates := map[string]any{"stage": r.Stage, "report_seq": r.Seq, "heartbeat_at": now, "steps_json": mustJSON(steps)}
		if allowed {
			a.SubmitStartedAt = &now
			updates["submit_started_at"] = now
		}
		taskUpdates := map[string]any{"updated_at": now}
		awaitingHuman := r.Stage == model.AttemptStageAwaitingHuman && v.Status == model.StatusRunning
		if awaitingHuman {
			updates["paused_stage"] = previousStage
			updates["last_resume_revision"] = nil
			a.Status = model.AttemptStatusAwaitingHuman
			v.Status = model.StatusAwaitingHuman
			updates["status"] = a.Status
			taskUpdates["status"] = v.Status
		}
		if r.SceneParked && a.ReliablyParkedAt == nil {
			if a.PausedStage == nil && !awaitingHuman {
				return ErrConflict
			}
			updates["automatic_slot"], updates["reliably_parked_at"] = nil, now
			a.AutomaticSlot, a.ReliablyParkedAt = nil, &now
		}

		// Bind permission to the task authorization/version as well as the
		// report version, so concurrent cancellation cannot be overwritten.
		if e := updateTask(tx, v, taskUpdates); e != nil {
			return e
		}
		if e := updateAttempt(tx, a, updates); e != nil {
			return e
		}
		v.Revision++
		if awaitingHuman {
			if e := audit(tx, user, v.ID, "publication.awaiting_human", v.Revision); e != nil {
				return e
			}
			if s.PublishPolicy != nil {
				_ = syncstate.PauseAccount(tx, syncstate.AccountTarget{
					MediaAccountID: v.MediaAccountID,
					OperatorID:     v.OperatorID,
					TeamID:         v.TeamID,
					Platform:       v.Platform,
				}, "awaiting_human", "发布触发安全验证或登录校验，已联动暂停该账号排队发稿与同步", now)
			}
		}
		out = parentFeedback(v, a, parent)
		out.AllowSubmit = allowed && a.Input.AutomaticallySubmits()
		out.AllowManualHandoff = allowed && !a.Input.AutomaticallySubmits()
		return advanceBatch(tx, parent, now)
	})
	return out, e
}
func (s ExecutionStore) Complete(candidate model.Task, user int64, r model.Completion, now time.Time) (model.ExecutionFeedback, error) {
	var out model.ExecutionFeedback
	result, e := model.ParseResult(r.Result)
	if e != nil {
		return out, ErrConflict
	}
	hash, e := model.CompletionHash(r.Seq, r.Result)
	if e != nil || hash != r.ResultHash {
		return out, ErrConflict
	}
	e = currentTransaction(s.DB, func(tx *gorm.DB) error {
		parent, e := lockTaskBatch(tx, candidate)
		if e != nil {
			return e
		}
		if e = lockPublishUse(tx, r.AttemptID); e != nil {
			return e
		}
		v, a, e := currentAttempt(tx, candidate.ID, user, r.AttemptID)
		if e != nil {
			return e
		}
		manual := !a.Input.AutomaticallySubmits()
		manualClose := manual && result.Status == model.StatusUncertain && r.SceneClosed
		autoUncertainClosed := !manual && result.Status == model.StatusUncertain && result.Evidence.SceneClosed
		if manual && !validManualResult(a, result, r.SceneClosed) {
			return ErrConflict
		}
		if r.ManualReceipt != nil && (!manual || a.ResultHash == nil) {
			return ErrConflict
		}
		if a.ResultHash != nil {
			if *a.ResultHash != r.ResultHash || a.ReportSeq != r.Seq {
				return ErrConflict
			}
			if r.ManualReceipt != nil {
				out, e = acceptManualReceipt(tx, parent, v, a, r, now)
				return e
			}
			if manualClose || autoUncertainClosed {
				patch := map[string]any{}
				if a.SceneClosedAt == nil {
					patch["scene_closed_at"] = now
				}
				if autoUncertainClosed && (a.AutomaticSlot != nil || a.ReliablyParkedAt == nil) {
					patch["automatic_slot"] = nil
					patch["reliably_parked_at"] = now
				}
				if len(patch) > 0 {
					if e = updateAttempt(tx, a, patch); e != nil {
						return e
					}
				}
				if e = releasePublishUse(tx, a.ID, now); e != nil {
					return e
				}
				out = parentFeedback(v, a, parent)
				return nil
			}
			if r.SceneClosed {
				if !result.Status.AwaitingPublicVerification() {
					return ErrConflict
				}
				if e = closeAcceptedScene(tx, a.ID, now); e != nil {
					return e
				}
			}
			out = parentFeedback(v, a, parent)
			return nil
		}
		if r.Seq == 0 || r.Seq <= a.ReportSeq || a.ResolvedAt != nil || a.Status == model.AttemptStatusCompleted {
			return ErrConflict
		}
		status := result.Status
		if r.SceneClosed && !manualClose && !status.AwaitingPublicVerification() {
			return ErrConflict
		}
		attemptStatus := model.AttemptStatusCompleted
		switch status {
		case model.StatusReviewing, model.StatusScheduled:
			scheduled := a.Input.ScheduledPublishAt != nil
			if (status == model.StatusScheduled) != scheduled || scheduled && result.Evidence.NotSubmitted {
				return ErrConflict
			}
			ev := result.Evidence
			if a.SubmitStartedAt == nil || result.PlatformWorkID == "" || ev.ReceiptID != result.PlatformWorkID || ev.PlatformUID != a.Input.PlatformUID || ev.BitProfileID != a.Input.BitProfileID || ev.VideoSHA256 != a.Input.VideoSHA256 || ev.CoverSHA256 != a.Input.CoverSHA256 || ev.PortraitCoverSHA256 != a.Input.PortraitCoverSHA256 || ev.SpaceCoverSHA256 != a.Input.SpaceCoverSHA256 {
				return ErrConflict
			}
		case model.StatusFailed:
			ev := result.Evidence
			if a.SubmitStartedAt != nil || !ev.NotSubmitted || !ev.SceneClosed || result.ErrorCode == "" || ev.PlatformUID != a.Input.PlatformUID || ev.BitProfileID != a.Input.BitProfileID || ev.VideoSHA256 != a.Input.VideoSHA256 || ev.CoverSHA256 != a.Input.CoverSHA256 || ev.PortraitCoverSHA256 != a.Input.PortraitCoverSHA256 || ev.SpaceCoverSHA256 != a.Input.SpaceCoverSHA256 {
				return ErrConflict
			}
		case model.StatusUncertain:
			attemptStatus = model.AttemptStatusInterrupted
		default:
			return ErrConflict
		}
		// Keep the complete original observation on the immutable attempt; task
		// links may later be corrected by an explicit verification.
		evidence := r.Result
		updates := map[string]any{"status": attemptStatus, "stage": model.AttemptStageFinished, "report_seq": r.Seq, "heartbeat_at": now, "finished_at": now, "result_status": status, "result_hash": r.ResultHash, "evidence_json": string(evidence), "error_code": optional(result.ErrorCode), "error_message": optional(result.ErrorMessage)}
		if manualClose || autoUncertainClosed {
			updates["scene_closed_at"] = now
		}
		if autoUncertainClosed {
			updates["automatic_slot"] = nil
			updates["reliably_parked_at"] = now
		}
		taskUpdates := map[string]any{"status": status, "updated_at": now, "platform_submission_id": optional(result.PlatformWorkID), "target_url": optional(result.WorkURL), "failure_code": optional(result.ErrorCode), "failure_message": optional(result.ErrorMessage)}
		if manual && status == model.StatusUncertain && a.SubmitStartedAt != nil {
			taskUpdates["failure_code"] = model.ManualSubmissionPending
		}
		taskStatus := status
		if status == model.StatusFailed && v.CancelRequestedAt != nil {
			// The failed branch above has verified the original, closed,
			// unsubmitted scene. Keep that observation on the immutable attempt.
			taskStatus = model.StatusCancelled
			taskUpdates["status"] = taskStatus
			taskUpdates["failure_code"] = nil
			taskUpdates["failure_message"] = nil
		}
		if status.AwaitingPublicVerification() {
			taskUpdates["accepted_at"] = now
			if status == model.StatusReviewing {
				taskUpdates["next_check_at"] = now
			} else {
				taskUpdates["next_check_at"] = nil
			}
		}
		if e := updateTask(tx, v, taskUpdates); e != nil {
			return e
		}
		if e := updateAttempt(tx, a, updates); e != nil {
			return e
		}
		if e := audit(tx, user, v.ID, "publication.result", v.Revision+1); e != nil {
			return e
		}
		if status.AwaitingPublicVerification() && (r.SceneClosed || result.Evidence.SceneClosed) {
			if e = closeAcceptedScene(tx, a.ID, now); e != nil {
				return e
			}
		} else if manualClose || autoUncertainClosed || attemptStatus == model.AttemptStatusCompleted && result.Evidence.SceneClosed {
			if e = releasePublishUse(tx, a.ID, now); e != nil {
				return e
			}
		}
		if (status == model.StatusFailed || status == model.StatusUncertain) && syncstate.IsRiskError(result.ErrorCode, result.ErrorMessage) {
			if s.PublishPolicy != nil {
				_ = syncstate.PauseAccount(tx, syncstate.AccountTarget{
					MediaAccountID: v.MediaAccountID,
					OperatorID:     v.OperatorID,
					TeamID:         v.TeamID,
					Platform:       v.Platform,
				}, result.ErrorCode, result.ErrorMessage, now)
			}
		}
		v.Status = taskStatus
		v.Revision++
		a.Status = attemptStatus
		a.ReportSeq = r.Seq
		a.ResultHash = &r.ResultHash
		out = parentFeedback(v, a, parent)
		return advanceBatch(tx, parent, now)
	})
	return out, e
}

func acceptManualReceipt(tx *gorm.DB, parent *model.Batch, v model.Task, a model.Attempt, r model.Completion, now time.Time) (model.ExecutionFeedback, error) {
	receipt := *r.ManualReceipt
	var out model.ExecutionFeedback
	if !receipt.Valid() {
		return out, ErrConflict
	}
	if a.ManualReceipt != nil {
		if *a.ManualReceipt != receipt {
			return out, ErrConflict
		}
		out = parentFeedback(v, a, parent)
		out.ManualReceiptID = receipt.ID
		return out, nil
	}
	if a.SubmitStartedAt == nil || a.ResolvedAt != nil || a.Status != model.AttemptStatusInterrupted ||
		a.ErrorCode == nil || *a.ErrorCode != model.ManualSubmissionPending ||
		v.Status != model.StatusUncertain || v.PlatformSubmissionID != nil ||
		(a.SceneClosedAt == nil && !r.SceneClosed) {
		return out, ErrConflict
	}
	scheduledAt := receipt.ScheduledAt()
	if scheduledAt != nil && !scheduledAt.After(*a.SubmitStartedAt) {
		return out, ErrConflict
	}
	if err := closeAcceptedScene(tx, a.ID, now); err != nil {
		return out, err
	}
	status := receipt.Status()
	taskUpdates := map[string]any{"status": status, "updated_at": now, "platform_submission_id": receipt.ID,
		"scheduled_publish_at": scheduledAt, "accepted_at": now, "failure_code": nil, "failure_message": nil,
		"next_check_at": nil, "check_stopped_at": nil}
	if status == model.StatusReviewing {
		taskUpdates["next_check_at"] = now
	}
	if err := updateTask(tx, v, taskUpdates); err != nil {
		return out, err
	}
	if err := updateAttempt(tx, a, map[string]any{"manual_receipt_json": mustJSON(receipt), "status": model.AttemptStatusCompleted,
		"result_status": status, "error_code": nil, "error_message": nil}); err != nil {
		return out, err
	}
	if err := auditDetails(tx, a.ExecutorUserID, v.ID, "publication.manual_receipt", map[string]any{
		"revision": v.Revision + 1, "manual_receipt": receipt,
	}); err != nil {
		return out, err
	}
	v.Status, v.Revision = status, v.Revision+1
	a.Status = model.AttemptStatusCompleted
	out = parentFeedback(v, a, parent)
	out.ManualReceiptID = receipt.ID
	return out, advanceBatch(tx, parent, now)
}

func validManualResult(a model.Attempt, result model.ExecutionResult, closeAck bool) bool {
	if result.Status == model.StatusFailed {
		return !closeAck
	}
	ev := result.Evidence
	if result.Status != model.StatusUncertain || result.PlatformWorkID != "" || result.WorkURL != "" || ev.ReceiptID != "" ||
		ev.SceneClosed || ev.NotSubmitted {
		return false
	}
	if a.SubmitStartedAt == nil && !closeAck {
		return true
	}
	return verified(a, model.ExecutionReport{PlatformUID: ev.PlatformUID, BitProfileID: ev.BitProfileID,
		VideoSHA256: ev.VideoSHA256, CoverSHA256: ev.CoverSHA256, PortraitCoverSHA256: ev.PortraitCoverSHA256,
		SpaceCoverSHA256: ev.SpaceCoverSHA256})
}

// The original receipt packet remains immutable. This later acknowledgement
// records only verified closure of its own publishing scene.
func closeAcceptedScene(tx *gorm.DB, attempt uint64, now time.Time) error {
	if err := tx.Model(&model.Attempt{}).Where("id=? AND scene_closed_at IS NULL", attempt).
		UpdateColumn("scene_closed_at", now).Error; err != nil {
		return err
	}
	return releasePublishUse(tx, attempt, now)
}

func parentFeedback(v model.Task, a model.Attempt, b *model.Batch) model.ExecutionFeedback {
	out := feedback(v, a)
	if stoppedParent(b) {
		out.StopRequested = true
		if out.StopReason == "" {
			out.StopReason = "PUBLICATION_BATCH_STOPPED"
		}
	}
	return out
}

func optional(v string) any {
	if v == "" {
		return nil
	}
	return v
}
