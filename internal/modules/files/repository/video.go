package repository

import (
	"errors"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"gorm.io/gorm"
)

func (s Store) BeginVideoDelete(id int64) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := LockAvailable(tx, []int64{id}); err != nil {
			return err
		}
		exists, err := VideoRegistered(tx, id)
		if err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		if s.CheckReferences == nil {
			return errors.New("file reference checker is not configured")
		}
		if err := s.CheckReferences(tx, id); err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM video_asset WHERE file_id=?", id).Error; err != nil {
			return err
		}
		return MarkDeleted(tx, id)
	})
}
func MarkDeleted(tx *gorm.DB, id int64) error {
	result := tx.Exec("UPDATE operations_files SET deleted_at=? WHERE id=? AND deleted_at IS NULL", time.Now().UTC(), id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrNotFound
	}
	return nil
}
func VideoRegistered(tx *gorm.DB, id int64) (bool, error) {
	var count int64
	err := tx.Table("video_asset").Where("file_id=?", id).Count(&count).Error
	return count > 0, err
}

func VideoFiles(tx *gorm.DB, ids []int64) ([]model.File, error) {
	var rows []model.File
	err := tx.Table("operations_files f").Select("f.*").Joins("JOIN video_asset v ON v.file_id=f.id").Where("f.id IN ? AND f.type='video' AND f.deleted_at IS NULL AND f.uploaded_at IS NOT NULL AND f.bucket_key<>'' AND f.object_key<>'' AND NOT f.original_removal_pending", ids).Find(&rows).Error
	return rows, err
}
