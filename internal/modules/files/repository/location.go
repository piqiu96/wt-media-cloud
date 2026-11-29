package repository

import (
	"context"
	"fmt"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"gorm.io/gorm"
)

// BackfillLocations preserves each object's actual location and all file IDs.
// The guarded update allows safe reruns and avoids overwriting concurrent writes.
func BackfillLocations(ctx context.Context, db *gorm.DB, cfg config.ObjectStorageConfig) error {
	var batch []model.File
	return db.WithContext(ctx).Model(&model.File{}).
		Select("id", "object_key").Where("bucket_key='' AND object_key<>''").
		FindInBatches(&batch, 200, func(_ *gorm.DB, _ int) error {
			for _, f := range batch {
				bucket, key, err := storage.ResolveObjectLocation(f.ObjectKey, cfg)
				if err != nil {
					return fmt.Errorf("decode file location %d: %w", f.ID, err)
				}
				if err := db.WithContext(ctx).Exec("UPDATE operations_files SET bucket_key=?, object_key=? WHERE id=? AND bucket_key='' AND object_key=?", bucket, key, f.ID, f.ObjectKey).Error; err != nil {
					return err
				}
			}
			return nil
		}).Error
}
