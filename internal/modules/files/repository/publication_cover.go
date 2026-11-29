package repository

import (
	"context"
	"encoding/json"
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
				return nil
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
		if err := tx.Model(&model.File{}).Where("id=?", current.ID).Updates(map[string]any{
			"object_key": next.ObjectKey, "bucket_key": next.BucketKey, "size_bytes": next.SizeBytes,
			"sha256": next.SHA256, "metadata_json": string(next.MetadataJSON), "thumbnail_key": nil,
			"uploaded_at": next.UploadedAt, "updated_at": next.UpdatedAt,
			"extension": next.Extension, "content_type": next.ContentType,
		}).Error; err != nil {
			return err
		}
		if obsolete.Location != "" {
			if err := tx.Create(&obsolete).Error; err != nil {
				return err
			}
		}
		current = next
		return nil
	})
	return current, obsolete, err
}

// ReplacedObject names an immutable object superseded by a committed file update.
// Its unique object key is never selected by future uploads.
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

func (s Store) ForgetReplacedObject(ctx context.Context, id int64) error {
	return s.DB.WithContext(ctx).Delete(&ReplacedObject{}, id).Error
}
