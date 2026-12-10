package interaction

import (
	"context"
	"database/sql"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/modules/localagent"
	publish "github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	claimTaskKind          = "interaction"
	claimSyncKind          = "comment_sync"
	claimReceiptRetention  = 7 * 24 * time.Hour
	claimCleanupBatchLimit = 500
)

type claimReceipt struct {
	OwnerID    int64  `gorm:"primaryKey;autoIncrement:false"`
	Kind       string `gorm:"primaryKey"`
	RequestKey string `gorm:"primaryKey"`
	SessionID  string
	SubjectID  *uint64
	LeaseToken *string
	Cancelled  bool
	CreatedAt  time.Time
}

func (claimReceipt) TableName() string { return "interaction_claim_request" }

func claimWithReceipt(db *gorm.DB, auth localagent.AgentAuth, kind string, in claimOptions, now time.Time, run func(*gorm.DB) (any, uint64, string, error)) (any, error) {
	if !validLease(in.RequestKey) {
		return nil, ErrInteractionInvalid
	}
	var result any
	err := db.Transaction(func(tx *gorm.DB) error {
		receipt := claimReceipt{OwnerID: auth.Claims.UserID, Kind: kind, RequestKey: in.RequestKey, SessionID: auth.Claims.SessionID, CreatedAt: now}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&receipt).Error; err != nil {
			return err
		}
		key := tx.Model(&claimReceipt{}).Where("owner_id=? AND kind=? AND request_key=?", receipt.OwnerID, kind, in.RequestKey)
		if err := key.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&receipt).Error; err != nil {
			return err
		}
		if in.SettleUnreceived {
			if receipt.SubjectID != nil && !receipt.Cancelled {
				if err := settleUnreceived(tx, receipt, now); err != nil {
					return err
				}
			}
			result = map[string]bool{"settled": true}
			return key.Update("cancelled", true).Error
		}
		if receipt.Cancelled || receipt.SessionID != auth.Claims.SessionID || receipt.SubjectID != nil {
			return nil
		}
		value, subject, lease, err := run(tx)
		if err != nil {
			return err
		}
		if subject == 0 {
			return key.Delete(&claimReceipt{}).Error
		}
		result = value
		return key.Updates(map[string]any{"subject_id": subject, "lease_token": lease}).Error
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	return result, err
}

func settleUnreceived(tx *gorm.DB, receipt claimReceipt, now time.Time) error {
	if receipt.LeaseToken == nil {
		return ErrInteractionConflict
	}
	if receipt.Kind == claimSyncKind {
		var sync syncRecord
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&sync, "work_id=?", *receipt.SubjectID).Error; err != nil {
			return wrapState(err)
		}
		if sync.ProfileUseID == nil || sync.LeaseToken == nil || *sync.LeaseToken != *receipt.LeaseToken {
			return nil
		}
		if sync.ReportHash != nil {
			return ErrInteractionConflict
		}
		if ok, err := publish.CheckUnopenedInteraction(tx, *sync.ProfileUseID); err != nil {
			return err
		} else if !ok {
			return ErrInteractionConflict
		}
		if err := publish.CloseInteractionProfile(tx, *sync.ProfileUseID, now); err != nil {
			return err
		}
		return tx.Model(&sync).Updates(map[string]any{"profile_use_id": nil, "lease_token": nil, "agent_session_id": nil, "requested_at": now, "due_at": now}).Error
	}
	var preview TaskItem
	if err := tx.Select("task_id").Take(&preview, "id=?", *receipt.SubjectID).Error; err != nil {
		return wrapState(err)
	}
	var task Task
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&task, "id=? AND operator_id=?", preview.TaskID, receipt.OwnerID).Error; err != nil {
		return wrapState(err)
	}
	var item TaskItem
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&item, "id=? AND task_id=?", *receipt.SubjectID, task.ID).Error; err != nil {
		return wrapState(err)
	}
	if item.ProfileUseID == nil || item.LeaseToken == nil || *item.LeaseToken != *receipt.LeaseToken {
		return nil
	}
	if item.ReportHash != nil || item.Status != statusRunning {
		return ErrInteractionConflict
	}
	if ok, err := publish.CheckUnopenedInteraction(tx, *item.ProfileUseID); err != nil {
		return err
	} else if !ok {
		return ErrInteractionConflict
	}
	if err := publish.CloseInteractionProfile(tx, *item.ProfileUseID, now); err != nil {
		return err
	}
	err := tx.Model(&item).Updates(map[string]any{"status": statusQueued, "profile_use_id": nil, "lease_token": nil, "agent_session_id": nil}).Error
	if err != nil {
		return err
	}
	return summarizeTask(tx, task, now)
}

func CleanupClaimRequests(ctx context.Context, now time.Time) error {
	cutoff := now.Add(-claimReceiptRetention)
	return database.DB().WithContext(ctx).
		Exec("DELETE FROM interaction_claim_request WHERE created_at < ? LIMIT ?", cutoff, claimCleanupBatchLimit).Error
}
