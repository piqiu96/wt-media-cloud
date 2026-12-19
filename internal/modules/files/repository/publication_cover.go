package repository

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SavePublicationCover holds the same file lock used when creating references.
// Existing content stays readable until a replacement has been written and verified.
func (s Store) SavePublicationCover(ctx context.Context, seed model.File, digest string, metadata model.ImageMetadata, write func(model.File) (model.File, error)) (model.File, ReplacedObject, error) {
	var current model.File
	var obsolete ReplacedObject
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("publication_cover_slot=? AND owner_id=? AND deleted_at IS NULL", *seed.PublicationCoverSlot, seed.OwnerID).Take(&current).Error; err != nil {
			return missing(err)
		}
		if current.OriginalRemovalPending || current.ReclaimedObjectKey != nil {
			return ErrInUse
		}
		if current.UploadedAt != nil {
			var previous model.ImageMetadata
			if current.SHA256 == digest && json.Unmarshal(current.MetadataJSON, &previous) == nil && previous.OriginType == metadata.OriginType && previous.RenderInputHash == metadata.RenderInputHash {
				return protectCurrentCover(tx, current)
			}
			if err := (Store{DB: tx, CheckReferences: s.CheckReferences}).References(current.ID); err != nil {
				return err
			}
			obsolete = ReplacedObject{FileID: current.ID, Location: current.ObjectLocation(), CreatedAt: time.Now().UTC()}
		}
		if err := LockAvailable(tx, metadata.ReferenceFileIDs); err != nil {
			return err
		}
		next, err := write(current)
		if err != nil {
			return err
		}
		if err := updatePublicationCover(tx, next); err != nil {
			return err
		}
		if err := protectCurrentCover(tx, next); err != nil {
			return err
		}
		if obsolete.Location == "" || obsolete.Location == next.ObjectLocation() {
			obsolete = ReplacedObject{}
		} else {
			if err := tx.Create(&obsolete).Error; err != nil {
				return err
			}
		}
		current = next
		return nil
	})
	if err != nil {
		return model.File{}, ReplacedObject{}, err
	}
	return current, obsolete, nil
}

func updatePublicationCover(tx *gorm.DB, file model.File) error {
	// The model treats metadata as read-only. Write it explicitly with the
	// verified dimensions and provenance when installing the original.
	return tx.Exec(`UPDATE operations_files SET object_key=?,bucket_key=?,size_bytes=?,sha256=?,metadata_json=?,thumbnail_key=NULL,
		uploaded_at=?,updated_at=?,extension=?,content_type=? WHERE id=?`,
		file.ObjectKey, file.BucketKey, file.SizeBytes, file.SHA256, string(file.MetadataJSON),
		file.UploadedAt, file.UpdatedAt, file.Extension, file.ContentType, file.ID).Error
}

// ReplaceSavedPublicationCover moves a verified object into an existing file
// record. The caller holds both file locks and saves the business reference in
// the same transaction. The old object is collected only after commit.
func ReplaceSavedPublicationCover(tx *gorm.DB, current, replacement model.File) (model.File, error) {
	now := time.Now().UTC()
	obsolete := []ReplacedObject{{FileID: current.ID, Location: current.ObjectLocation(), CreatedAt: now}}
	if replacement.ThumbnailKey != nil {
		thumb := model.File{BucketKey: replacement.BucketKey, ObjectKey: *replacement.ThumbnailKey}
		obsolete = append(obsolete, ReplacedObject{FileID: replacement.ID, Location: thumb.ObjectLocation(), CreatedAt: now})
	}
	if err := tx.Delete(&model.File{}, replacement.ID).Error; err != nil {
		return model.File{}, err
	}
	current.BucketKey, current.ObjectKey = replacement.BucketKey, replacement.ObjectKey
	current.SizeBytes, current.SHA256, current.MetadataJSON = replacement.SizeBytes, replacement.SHA256, replacement.MetadataJSON
	current.Extension, current.ContentType = replacement.Extension, replacement.ContentType
	current.UploadedAt, current.ThumbnailKey, current.UpdatedAt = replacement.UploadedAt, nil, now
	if err := updatePublicationCover(tx, current); err != nil {
		return model.File{}, err
	}
	if err := protectCurrentCover(tx, current); err != nil {
		return model.File{}, err
	}
	if obsolete[0].Location == "" || obsolete[0].Location == current.ObjectLocation() {
		obsolete = obsolete[1:]
	}
	if len(obsolete) == 0 {
		return current, nil
	}
	return current, tx.Create(&obsolete).Error
}

// ReplacedObject names an immutable object superseded by a committed file update.
type ReplacedObject struct {
	ID        int64
	FileID    int64
	Location  string
	CreatedAt time.Time
}

func (ReplacedObject) TableName() string { return "operations_file_replaced_objects" }

func (s Store) ReplacedObjects(ctx context.Context, after int64, size int) ([]ReplacedObject, error) {
	var items []ReplacedObject
	err := s.DB.WithContext(ctx).Where("id>?", after).Order("id ASC").Limit(size).Find(&items).Error
	return items, err
}

func protectCurrentCover(tx *gorm.DB, current model.File) error {
	return tx.Where("file_id=? AND location=?", current.ID, current.ObjectLocation()).Delete(&ReplacedObject{}).Error
}

func (s Store) RemoveReplacedObject(ctx context.Context, item ReplacedObject, remove func() error) error {
	bucket, key, err := storage.ObjectLocationParts(item.Location)
	if err != nil {
		return err
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		lock := clause.Locking{Strength: "UPDATE"}
		var owner model.File
		if err := tx.Clauses(lock).Select("id").Where("id=?", item.FileID).Take(&owner).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		var pending ReplacedObject
		err := tx.Clauses(lock).Where("id=? AND file_id=? AND location=?", item.ID, item.FileID, item.Location).Take(&pending).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&model.File{}).Where("bucket_key=? AND (object_key=? OR thumbnail_key=?)", bucket, key, key).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			if err := remove(); err != nil {
				return err
			}
		}
		return tx.Delete(&pending).Error
	})
}
