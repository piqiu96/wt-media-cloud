package repository

import (
	"errors"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func ReserveInteractionProfile(tx *gorm.DB, owner int64, publicationID uint64, mainID, profileID, kind string, windowLimit uint16, now time.Time) (uint64, error) {
	if err := admissionOpen(tx); err != nil {
		return 0, err
	}
	queued, err := publicationWaitingForProfile(tx, mainID, profileID, now)
	if err != nil {
		return 0, err
	}
	if queued {
		return 0, ErrCapacityWait
	}
	use, err := tryProfileUse(tx, owner, model.Task{ID: publicationID}, model.ExecutionInput{BitMainUserID: mainID, BitProfileID: profileID}, kind, windowLimit, now)
	if duplicateIndex(err, "uq_publication_window_slot") {
		err = ErrCapacityWait
	}
	return use.ID, err
}

func publicationWaitingForProfile(tx *gorm.DB, mainID, profileID string, now time.Time) (bool, error) {
	var queued int64
	err := tx.Table("publication_task t").Joins(`JOIN browser_profiles p ON p.id=CAST(t.resource_snapshot_json->>'$.browser_profile_id' AS UNSIGNED)`).
		Where(`p.bit_main_user_id=? AND p.bit_profile_id=? AND t.status='queued' AND t.authorized_at IS NOT NULL
 AND t.cancel_requested_at IS NULL AND (t.not_before IS NULL OR t.not_before<=?)
 AND (t.batch_id IS NULL OR EXISTS (SELECT 1 FROM publication_batch b WHERE b.id=t.batch_id
 AND b.execution_status='running' AND b.stopped_at IS NULL AND b.group_ended_at IS NULL AND b.execution_group_no=t.execution_group_no))`, mainID, profileID, now).Count(&queued).Error
	return queued > 0, err
}

func CanRetainInteractionProfile(tx *gorm.DB, useID uint64, mainID, profileID string, now time.Time) (bool, error) {
	active, err := HoldsInteractionProfile(tx, useID, mainID, profileID, false)
	if err != nil || !active {
		return false, err
	}
	queued, err := publicationWaitingForProfile(tx, mainID, profileID, now)
	return !queued, err
}

func HoldsInteractionProfile(tx *gorm.DB, useID uint64, mainID, profileID string, requireOpened bool) (bool, error) {
	q := tx.Model(&model.ProfileUse{}).Where("id=? AND released_at IS NULL AND bit_main_user_id=? AND bit_profile_id=?", useID, mainID, profileID)
	if requireOpened {
		q = q.Where("interaction_opened_at IS NOT NULL")
	}
	var active int64
	err := q.Count(&active).Error
	return active == 1, err
}

func CloseInteractionProfile(tx *gorm.DB, useID uint64, now time.Time) error {
	return tx.Model(&model.ProfileUse{}).Where("id=? AND kind IN ? AND released_at IS NULL", useID, []string{"interaction", "comment_sync"}).
		Updates(map[string]any{"released_at": now, "disposition": "closed"}).Error
}

func AuthorizeInteractionOpen(tx *gorm.DB, useID uint64, now time.Time) (bool, error) {
	var use struct {
		AcquiredAt          time.Time
		InteractionOpenedAt *time.Time
	}
	err := tx.Table("publication_profile_use").Clauses(clause.Locking{Strength: "UPDATE"}).Select("acquired_at,interaction_opened_at").Take(&use, "id=? AND kind IN ? AND released_at IS NULL", useID, []string{"interaction", "comment_sync"}).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if use.InteractionOpenedAt != nil {
		return true, nil
	}
	if !now.Before(use.AcquiredAt.Add(InteractionOpenWindow)) {
		return false, nil
	}
	return true, tx.Table("publication_profile_use").Where("id=?", useID).Update("interaction_opened_at", now).Error
}

const InteractionOpenWindow = 90 * time.Second

func CheckUnopenedInteraction(tx *gorm.DB, useID uint64) (bool, error) {
	var use struct{ InteractionOpenedAt *time.Time }
	err := tx.Table("publication_profile_use").Clauses(clause.Locking{Strength: "UPDATE"}).Select("interaction_opened_at").Take(&use, "id=? AND kind IN ? AND released_at IS NULL", useID, []string{"interaction", "comment_sync"}).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return use.InteractionOpenedAt == nil, err
}

func ExpiredUnopenedInteractionUses(db *gorm.DB, now time.Time) ([]uint64, error) {
	var ids []uint64
	err := db.Table("publication_profile_use").Where("kind IN ? AND released_at IS NULL AND interaction_opened_at IS NULL AND acquired_at<=?", []string{"interaction", "comment_sync"}, now.Add(-InteractionOpenWindow)).Order("id").Limit(100).Pluck("id", &ids).Error
	return ids, err
}
