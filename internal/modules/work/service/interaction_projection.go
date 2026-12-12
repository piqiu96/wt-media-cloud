package service

import (
	"errors"
	"time"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func ReadInteractionWork(tx *gorm.DB, actor identity.PublicUser, id uint64, lock bool) (model.Work, error) {
	var target model.Work
	q := tx.Where("id=?", id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Take(&target).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && !CanRead(actor, target) {
		return model.Work{}, ErrNotFound
	}
	return target, err
}

func UpdateCommentProjection(tx *gorm.DB, id uint64, total, unread uint, pinned bool, summary string, _ time.Time) error {
	return UpdateCommentProjectionWithLast(tx, id, total, unread, pinned, summary, nil)
}

func UpdateCommentProjectionWithLast(tx *gorm.DB, id uint64, total, unread uint, pinned bool, summary string, lastCommentedAt *time.Time) error {
	if id == 0 || unread > total || !pinned && summary != "" {
		return ErrInvalid
	}
	updates := map[string]any{
		"comment_count": total, "unread_comment_count": unread,
		"has_pinned_comment": pinned, "pinned_comment_summary": summary,
	}
	if lastCommentedAt != nil {
		updates["last_commented_at"] = lastCommentedAt
	} else if total == 0 {
		updates["last_commented_at"] = nil
	}
	return tx.Model(&model.Work{}).Where("id=?", id).Updates(updates).Error
}

func LockInteractionWorkForOwner(tx *gorm.DB, owner int64, id uint64) (model.Work, error) {
	var target model.Work
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&target, "id=? AND operator_id=?", id, owner).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return target, ErrNotFound
	}
	return target, err
}
