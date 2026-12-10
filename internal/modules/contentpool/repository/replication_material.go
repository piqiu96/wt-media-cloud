package repository

import (
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/modules/contentpool/model"
	"gorm.io/gorm"
)

var ErrReplicationSourceUnavailable = errors.New("replication source is unavailable in this category")

func MaterializeReplicationSource(input model.SourceContent, raw json.RawMessage) (int64, bool, error) {
	return materializeReplicationSource(database.DB(), input, raw)
}

func materializeReplicationSource(db *gorm.DB, input model.SourceContent, raw json.RawMessage) (int64, bool, error) {
	if input.CategoryID == nil || *input.CategoryID <= 0 {
		return 0, false, ErrReplicationSourceUnavailable
	}
	var materialID int64
	err := db.Transaction(func(tx *gorm.DB) error {
		lookup := func() (model.SourceContent, error) {
			return scanSource(tx.Raw(`SELECT `+sourceColumns+` FROM source_contents WHERE team_id=? AND platform=? AND platform_content_id=? FOR UPDATE`, input.TeamID, input.Platform, input.PlatformContentID).Row())
		}
		source, err := lookup()
		if errors.Is(err, sql.ErrNoRows) && len(raw) != 0 {
			source, err = createSource(tx, input, raw)
			if errors.Is(err, errDuplicate) {
				source, err = lookup()
			}
		}
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if source.CategoryID == nil || *source.CategoryID != *input.CategoryID || source.Status == model.StatusIgnored {
			return ErrReplicationSourceUnavailable
		}
		if input.SourceType == "replication_upload" && (source.SourceType != input.SourceType || source.CreatedBy != input.CreatedBy) {
			return ErrReplicationSourceUnavailable
		}
		if source.MaterialID != nil {
			materialID = *source.MaterialID
			return nil
		}
		material, err := materialize(tx, source.ID, int64(input.CreatedBy), input.CreatedAt)
		materialID = material.ID
		return err
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	return materialID, materialID > 0, err
}
