package repository

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const manualCheckCooldown = 30 * time.Second

func (s ExecutionStore) RequestPublicCheck(id uint64, actor int64, revision uint64, now time.Time) (model.Task, error) {
	var task model.Task
	err := currentTransaction(s.DB, func(tx *gorm.DB) error {
		v, err := taskSnapshot(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if v.OperatorID != actor {
			return ErrNotFound
		}
		if v.Status.AwaitingPublicVerification() && v.ManualCheckRequestedAt != nil && v.Revision == revision+1 {
			return nil // An identical request already scheduled this read.
		}
		if v.Revision != revision || !v.Status.AwaitingPublicVerification() ||
			v.CurrentAttemptID == nil || v.PlatformSubmissionID == nil || *v.PlatformSubmissionID == "" {
			return ErrConflict
		}
		// 已定时待公开须到达平台预约公开时间后才允许触发「重新核验」。
		if v.Status == model.StatusScheduled && (v.ScheduledPublishAt == nil || now.Before(*v.ScheduledPublishAt)) {
			return ErrConflict
		}
		// 30 秒冷却防误连点（基于独立的 last_manual_check_at，不被快速核验回写清空）。
		cooldownBase := v.LastManualCheckAt
		if cooldownBase == nil {
			cooldownBase = v.ManualCheckRequestedAt
		}
		if cooldownBase != nil && now.Sub(*cooldownBase) < manualCheckCooldown {
			return ErrConflict
		}
		if err = updateTask(tx, v, map[string]any{
			"manual_check_requested_at": now, "last_manual_check_at": now, "next_check_at": now, "check_stopped_at": nil, "check_retry_available": false,
			"check_browser_used_at": nil, "check_not_found_count": 0,
			"last_check_message": "等待本机执行原稿核验", "updated_at": now,
		}); err != nil {
			return err
		}
		logPublishEvent("info", publishLogFields{
			Event: "publication.check_requested", TaskID: v.ID, AttemptID: *v.CurrentAttemptID, Platform: v.Platform, UID: v.PlatformAccountUID, Stage: string(v.Status),
		})
		return auditDetails(tx, actor, id, "publication.check_requested", map[string]any{
			"attempt_id": *v.CurrentAttemptID, "revision": revision + 1,
		})
	})
	if err == nil {
		task, err = s.Get(id)
	}
	return task, err
}

func (s ExecutionStore) ReportPublicCheckProgress(actor model.CheckActor, task uint64, in model.PublicCheckProgress) error {
	messages := map[string]string{"api": "正在通过 API 查询原稿", "browser": "正在通过浏览器核验原稿", "report": "正在回报原稿核验结果", "close": "等待确认本轮核验窗口已关闭"}
	message, valid := messages[in.Stage]
	if !valid || !actor.Current || in.Generation == 0 || in.ReservationID == 0 {
		return ErrConflict
	}
	return currentTransaction(s.DB, func(tx *gorm.DB) error {
		var intent model.PublicCheckRequest
		if err := tx.Where("owner_id=? AND reservation_id=? AND agent_session_id=?", actor.UserID, in.ReservationID, actor.SessionID).Take(&intent).Error; err != nil {
			return missing(err)
		}
		use, err := lockedCheckUse(tx, in.ReservationID, actor.UserID)
		if err != nil {
			return err
		}
		if use.PublicationID != task || use.ReleasedAt != nil || use.CheckGeneration == nil || *use.CheckGeneration != in.Generation ||
			use.CheckRevision == nil {
			return ErrProfileUse
		}
		if in.Stage == "browser" && use.CheckWindowLimit > 0 {
			if !use.CheckBrowserFallbackAllowed {
				return ErrProfileUse
			}
			if err = admissionOpen(tx); err != nil {
				return err
			}
			if use.WindowSlot == 0 {
				slot, e := freeWindowSlot(tx, actor.UserID, use.CheckWindowLimit)
				if e != nil {
					return e
				}
				if slot == 0 {
					return ErrCapacityWait
				}
				e = tx.Model(&model.ProfileUse{}).Where("id=? AND window_slot=0", use.ID).UpdateColumn("window_slot", slot).Error
				if duplicateIndex(e, "uq_publication_profile_use") {
					return ErrProfileUse
				}
				if duplicateIndex(e, "uq_publication_window_slot") {
					return ErrCapacityWait
				}
				if e != nil {
					return e
				}
			}
		}
		result := tx.Model(&model.Task{}).Where("id=? AND revision=? AND check_generation=? AND status IN ? AND (check_stopped_at IS NULL OR manual_check_requested_at IS NOT NULL)", task, *use.CheckRevision, in.Generation, []model.Status{model.StatusReviewing, model.StatusScheduled}).
			UpdateColumns(map[string]any{"last_check_message": message, "updated_at": s.planNow(time.Now())})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 && in.Stage == "browser" && use.CheckWindowLimit > 0 {
			return ErrProfileUse
		}
		return nil
	})
}

func stopUnclaimedManualChecks(db *gorm.DB, now time.Time) error {
	return db.Model(&model.Task{}).Where("status IN ? AND manual_check_requested_at<=?", []model.Status{model.StatusReviewing, model.StatusScheduled}, now.Add(-2*time.Minute)).
		Where("NOT EXISTS (SELECT 1 FROM publication_profile_use p WHERE p.publication_id=publication_task.id AND p.kind='check' AND p.released_at IS NULL)").
		UpdateColumns(map[string]any{"manual_check_requested_at": nil, "check_retry_available": true, "next_check_at": nil,
			"last_check_message": "本机暂未领取核验，请检查起飞桌面端是否在线后重试"}).Error
}

func stopReleasedManualCheck(tx *gorm.DB, use model.ProfileUse) error {
	if use.CheckRevision == nil || use.CheckGeneration == nil {
		return ErrProfileUse
	}
	return tx.Model(&model.Task{}).Where("id=? AND status IN ? AND revision=? AND check_generation=? AND manual_check_requested_at IS NOT NULL",
		use.PublicationID, []model.Status{model.StatusReviewing, model.StatusScheduled}, *use.CheckRevision, *use.CheckGeneration).
		UpdateColumns(map[string]any{"manual_check_requested_at": nil, "check_retry_available": true, "next_check_at": nil,
			"last_check_message": "本轮核验未完成，请检查原账号和起飞桌面端后重试"}).Error
}

func scheduledReceiptMatches(v model.Task, a model.Attempt) bool {
	if v.PlatformSubmissionID == nil || *v.PlatformSubmissionID == "" || v.ScheduledPublishAt == nil || v.AcceptedAt == nil {
		return false
	}
	appointment := a.Input.ScheduledPublishAt
	var receipt string
	if a.ManualReceipt != nil && !a.Input.AutomaticallySubmits() {
		appointment, receipt = a.ManualReceipt.ScheduledAt(), a.ManualReceipt.ID
	} else {
		result, err := model.ParseResult(a.Evidence)
		if err != nil || result.Status != model.StatusScheduled {
			return false
		}
		receipt = result.Evidence.ReceiptID
	}
	return receipt == *v.PlatformSubmissionID && appointment != nil && appointment.Equal(*v.ScheduledPublishAt)
}

// 只采用当前预约最近一轮已结算核验。观察窗口的关闭不能替代原发布现场的结束证据。
func scheduledRejectionEvidence(tx *gorm.DB, v model.Task, a model.Attempt) (model.VerificationEvidence, uint64, error) {
	if v.Platform != "bilibili" || v.CheckGeneration == 0 || !scheduledReceiptMatches(v, a) {
		return model.VerificationEvidence{}, 0, ErrConflict
	}
	var stored model.PublicationObservation
	err := tx.Table("publication_observation AS o").Select("o.*").
		Joins(`JOIN publication_profile_use p ON p.kind='check' AND p.publication_id=o.publication_id AND p.owner_id=o.observer_id
			AND p.attempt_id=o.attempt_id AND p.check_generation=o.generation AND p.check_revision=o.expected_revision
			AND p.observation_hash=o.observation_hash AND p.released_at IS NOT NULL`).
		Where("o.publication_id=? AND o.attempt_id=? AND o.observer_id=? AND o.generation=? AND o.expected_revision=?",
			v.ID, a.ID, v.OperatorID, v.CheckGeneration, v.Revision-1).Take(&stored).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.VerificationEvidence{}, 0, ErrConflict
	}
	if err != nil {
		return model.VerificationEvidence{}, 0, err
	}
	var observation model.ResultResolution
	if err = json.Unmarshal(stored.Observation, &observation); err != nil {
		return model.VerificationEvidence{}, 0, err
	}
	evidence := observation.Evidence
	if observation.Conclusion != model.StatusUncertain || observation.AttemptID != a.ID || observation.ExpectedRevision != stored.ExpectedRevision ||
		evidence.PlatformUID != a.Input.PlatformUID || evidence.Reason != "原稿件未通过，请到 B 站创作中心核对" {
		return model.VerificationEvidence{}, 0, ErrConflict
	}
	// Agent 已在同一账号读取单稿详情。精确核对回执和 UID，排除未找到、私密和未知平台状态。
	prefix := "B 站单稿详情 aid=" + *v.PlatformSubmissionID + "，mid=" + a.Input.PlatformUID + "，state="
	details, hasPrefix := strings.CutPrefix(evidence.Basis, prefix)
	state, _, hasState := strings.Cut(details, "，no_public=")
	if !hasPrefix || !hasState || (state != "-2" && state != "-14") || evidence.WorkMatched || evidence.PubliclyAccessible {
		return model.VerificationEvidence{}, 0, ErrConflict
	}
	evidence.NoPublishableWork = true
	return evidence, stored.ID, nil
}
