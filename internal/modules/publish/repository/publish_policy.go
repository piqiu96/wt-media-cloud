package repository

import (
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"github.com/wt-media/wt-media-cloud/internal/shared/syncstate"
	"gorm.io/gorm"
)

// accountPublishBlocked 按单账号检查三道风控门禁：风控熔断暂停、单号日上限、单号发稿间隔（带稳定抖动）。
func accountPublishBlocked(tx *gorm.DB, candidate model.Task, policy config.PublishPolicyConfig, now time.Time) (bool, error) {
	if candidate.MediaAccountID == 0 {
		return false, nil
	}
	if paused, _, err := syncstate.IsAccountPaused(tx, candidate.MediaAccountID); err != nil {
		return false, err
	} else if paused {
		return true, nil
	}
	if limit := policy.DailyLimit(); limit > 0 {
		zone := time.FixedZone("Asia/Shanghai", 8*3600)
		local := now.In(zone)
		dayStart := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone).UTC()
		var todayCount int64
		err := tx.Table("publication_task").
			Where(`media_account_id=? AND id<>? AND (
				(status IN ('reviewing','scheduled','published') AND COALESCE(accepted_at, updated_at)>=?)
				OR (status='running' AND updated_at>=?)
			)`, candidate.MediaAccountID, candidate.ID, dayStart, dayStart).
			Count(&todayCount).Error
		if err != nil {
			return false, err
		}
		if int(todayCount) >= limit {
			return true, nil
		}
	}
	base, jitter := policy.AccountInterval(candidate.Platform)
	if base > 0 {
		var latest struct {
			LastAt *time.Time `gorm:"column:last_at"`
		}
		err := tx.Table("publication_task").
			Select("MAX(COALESCE(accepted_at, updated_at)) AS last_at").
			Where("media_account_id=? AND id<>? AND status IN ('running','reviewing','scheduled','published')", candidate.MediaAccountID, candidate.ID).
			Scan(&latest).Error
		if err != nil {
			return false, err
		}
		if latest.LastAt != nil {
			required := syncstate.DeterministicInterval(base, jitter, candidate.MediaAccountID, *latest.LastAt)
			if now.Sub(*latest.LastAt) < required {
				return true, nil
			}
		}
	}
	return false, nil
}
