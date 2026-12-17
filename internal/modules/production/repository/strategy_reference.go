package repository

import (
	"errors"

	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"gorm.io/gorm"
)

func lockStrategyVideos(tx *gorm.DB, item model.ComposeStrategy) error {
	err := files.LockTeamVideos(tx, item.TeamID, item.VideoFileIDs, item.Aspect)
	if errors.Is(err, files.ErrInvalid) || errors.Is(err, files.ErrNotFound) || errors.Is(err, files.ErrForbidden) {
		return ErrComposeConfigInvalid
	}
	return err
}

func StrategyFileReferenced(tx *gorm.DB, id int64) (bool, error) {
	var used bool
	err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM compose_strategies s
 JOIN compose_templates t ON t.id=s.compose_template_id AND t.version=s.compose_template_version
 JOIN JSON_TABLE(JSON_KEYS(t.schema_json,'$.properties'),'$[*]' COLUMNS(field_name VARCHAR(255) PATH '$')) fields
 JOIN JSON_TABLE(s.output_settings_json,'$[*]' COLUMNS(params JSON PATH '$.params')) settings
 WHERE JSON_UNQUOTE(JSON_EXTRACT(t.schema_json,CONCAT('$.properties.',JSON_QUOTE(fields.field_name),'.resource_type')))='video'
 AND JSON_EXTRACT(settings.params,CONCAT('$.',JSON_QUOTE(fields.field_name)))=CAST(? AS UNSIGNED))`, id).Scan(&used).Error
	return used, err
}
