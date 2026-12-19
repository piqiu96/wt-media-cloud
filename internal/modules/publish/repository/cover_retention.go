package repository

import (
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"gorm.io/gorm"
)

// CoverReclaimEligible only permits a dedicated cover used by a single settled
// task. Attempts and works may keep their historical references to the file.
func CoverReclaimEligible(tx *gorm.DB, id int64) (bool, error) {
	var activeBatches int64
	err := tx.Table("publication_batch_file f").Joins("JOIN publication_batch b ON b.id=f.batch_id").
		Where("f.file_id=? AND b.execution_status NOT IN ?", id, []string{model.BatchEnded, model.BatchCancelled}).Count(&activeBatches).Error
	if err != nil || activeBatches != 0 {
		return false, err
	}
	attempts := attemptsUsingCover(tx, id).Select("publication_id")
	var tasks []model.Task
	err = tasksUsingCover(tx, id).Or("id IN (?)", attempts).Limit(2).Find(&tasks).Error
	if err != nil || len(tasks) != 1 {
		return false, err
	}
	task := tasks[0]
	switch task.Status {
	case model.StatusPublished:
		if task.WorkID == nil || task.PublishedAt == nil {
			return false, nil
		}
	case model.StatusCancelled:
	default:
		return false, nil
	}
	if task.CheckRetryAvailable || task.NextCheckAt != nil || task.ManualCheckRequestedAt != nil {
		return false, nil
	}
	var pending int64
	err = tx.Model(&model.Attempt{}).Where("publication_id=? AND (status=? OR (status=? AND resolved_at IS NULL))", task.ID, model.AttemptStatusRunning, model.AttemptStatusInterrupted).Count(&pending).Error
	if err != nil || pending != 0 {
		return false, err
	}
	err = tx.Model(&model.ProfileUse{}).Where("publication_id=? AND released_at IS NULL", task.ID).Count(&pending).Error
	return pending == 0, err
}
