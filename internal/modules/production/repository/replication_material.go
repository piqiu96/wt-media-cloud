package repository

import (
	"time"

	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
)

func UpdateReplicationMaterialVideoState(observed model.Material, status model.VideoStatus, now time.Time) (bool, error) {
	// Worker 可能在入队后立即完成或失败，旧观察值不能再把新结果写回下载中。
	result := database.DB().Exec(`UPDATE materials SET video_status=?, video_error='', updated_at=? WHERE id=? AND team_id=? AND status='available' AND video_status=? AND updated_at=? AND COALESCE(source_object_key,'')=? AND video_prepared_at <=> ?`, status, now, observed.ID, observed.TeamID, observed.VideoStatus, observed.UpdatedAt, observed.SourceObjectKey, observed.VideoPreparedAt)
	return result.RowsAffected == 1, result.Error
}
