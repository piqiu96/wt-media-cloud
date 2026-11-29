package repository

import (
	"time"

	"gorm.io/gorm"
)

func (s Store) RegisterVideo(id int64) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := LockAvailable(tx, []int64{id}); err != nil {
			return err
		}
		return tx.Exec("INSERT INTO video_asset (file_id, created_at) VALUES (?, ?) ON DUPLICATE KEY UPDATE file_id=video_asset.file_id", id, time.Now().UTC()).Error
	})
}

func (s Store) UnregisterVideo(id int64) error {
	return s.DB.Exec("DELETE FROM video_asset WHERE file_id=?", id).Error
}

func VideoRegistered(tx *gorm.DB, id int64) (bool, error) {
	var count int64
	err := tx.Table("video_asset").Where("file_id=?", id).Count(&count).Error
	return count > 0, err
}
