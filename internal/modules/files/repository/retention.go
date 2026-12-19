package repository

import (
	"context"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CoverReclaimCheck func(*gorm.DB, int64) (bool, error)

// CoverReclaimCandidates returns system-generated cover originals (under
// file-ku/files/generated/) older than cutoff that already have a verified
// WebP thumbnail. User uploads, image library assets, and templates are never
// selected here.
func (s Store) CoverReclaimCandidates(ctx context.Context, cursor int64, maxItems int, cutoff time.Time) ([]model.File, error) {
	var items []model.File
	err := s.DB.WithContext(ctx).Where(
		"id>? AND object_key LIKE ? AND thumbnail_key IS NOT NULL AND uploaded_at IS NOT NULL AND deleted_at IS NULL AND updated_at < ?",
		cursor, model.GeneratedPrefix+"%", cutoff,
	).Order("id ASC").Limit(maxItems).Find(&items).Error
	return items, err
}

// MarkCoverReclaim prevents new original references. Storage I/O is done after
// this commit so a storage timeout cannot hold a publication transaction open.
func (s Store) MarkCoverReclaim(ctx context.Context, expected model.File, eligible CoverReclaimCheck) (bool, error) {
	ready := false
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var file model.File
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND object_key LIKE ? AND uploaded_at IS NOT NULL AND deleted_at IS NULL", expected.ID, model.GeneratedPrefix+"%").Take(&file).Error
		if err == gorm.ErrRecordNotFound {
			return nil
		}
		if err != nil {
			return err
		}
		if file.ThumbnailKey == nil || expected.ThumbnailKey == nil || *file.ThumbnailKey != *expected.ThumbnailKey || file.ObjectLocation() != expected.ObjectLocation() || file.SHA256 != expected.SHA256 {
			return nil
		}
		if file.OriginalRemovalPending {
			ready = true
			return nil
		}
		allowed, err := eligible(tx, file.ID)
		if err != nil || !allowed {
			return err
		}
		if err := tx.Model(&model.File{}).Where("id=?", file.ID).UpdateColumn("original_removal_pending", true).Error; err != nil {
			return err
		}
		ready = true
		return nil
	})
	return ready, err
}

func (s Store) FinishCoverReclaim(ctx context.Context, f model.File) error {
	return s.DB.WithContext(ctx).Model(&model.File{}).
		Where("id=? AND bucket_key=? AND object_key=? AND original_removal_pending", f.ID, f.BucketKey, f.ObjectKey).
		Updates(map[string]any{"reclaimed_object_key": f.ObjectKey, "object_key": "", "original_removal_pending": false, "updated_at": time.Now().UTC()}).Error
}

func abandonedCovers(query *gorm.DB, cutoff time.Time) *gorm.DB {
	return query.Where(`object_key LIKE ? AND updated_at < ? AND (uploaded_at IS NULL OR JSON_UNQUOTE(JSON_EXTRACT(metadata_json,'$.origin_type')) IN ?)`, model.PublicationPrefix+"%", cutoff, []string{"publication_crop", "publication_template"})
}

func (store Store) AbandonedCoverIDs(ctx context.Context, cursor int64, cutoff time.Time) ([]int64, error) {
	var ids []int64
	query := store.DB.WithContext(ctx).Model(&model.File{}).Where("id>? AND NOT original_removal_pending", cursor)
	err := abandonedCovers(query, cutoff).Order("id ASC").Limit(8).Pluck("id", &ids).Error
	return ids, err
}
func (store Store) BeginAbandonedCoverDelete(ctx context.Context, id int64, cutoff time.Time) (model.File, error) {
	store.DB = store.DB.WithContext(ctx)
	return store.beginDelete(id, &cutoff)
}
