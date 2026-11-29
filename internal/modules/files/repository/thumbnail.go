package repository

import (
	"context"
	"errors"

	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s Store) PendingThumbnails(ctx context.Context, after int64, size int) ([]model.File, error) {
	var items []model.File
	err := s.DB.WithContext(ctx).Where("id>? AND type='image' AND thumbnail_key IS NULL AND bucket_key<>'' AND object_key<>'' AND uploaded_at IS NOT NULL AND deleted_at IS NULL", after).
		Order("id ASC").Limit(size).Find(&items).Error
	return items, err
}

// PublishThumbnail serializes writes to the fixed key with replacement and deletion.
// Rendering occurs before taking this lock; the current original is rechecked under it.
func (s Store) PublishThumbnail(ctx context.Context, expected model.File, key string, put func() error) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current model.File
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND deleted_at IS NULL AND uploaded_at IS NOT NULL", expected.ID).Take(&current).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if current.ThumbnailKey != nil || current.ObjectLocation() != expected.ObjectLocation() || current.SHA256 != expected.SHA256 {
			return nil
		}
		if err := put(); err != nil {
			return err
		}
		return tx.Model(&model.File{}).Where("id=?", current.ID).UpdateColumn("thumbnail_key", key).Error
	})
}
