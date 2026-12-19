package repository

import (
	"errors"
	"github.com/wt-media/wt-media-cloud/internal/infra/media"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrNotFound = errors.New("file not found")
var ErrInUse = errors.New("file is referenced")

type ReferenceError struct{ Reason string }

func (e *ReferenceError) Error() string {
	return "文件正在被「" + e.Reason + "」使用，不能删除"
}
func (e *ReferenceError) Unwrap() error { return ErrInUse }

type Store struct {
	DB              *gorm.DB
	CheckReferences func(*gorm.DB, int64) error
}

func (s Store) Insert(f *model.File) error { return s.DB.Create(f).Error }
func (s Store) SetLocation(id int64, bucket, key string) error {
	return s.DB.Exec(`UPDATE operations_files SET bucket_key=?,object_key=? WHERE id=? AND uploaded_at IS NULL`, bucket, key, id).Error
}
func (s Store) Ready(f model.File) error {
	if !f.VideoAsset && len(f.ReferenceFileIDs) == 0 {
		return s.ready(f)
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := LockAvailable(tx, f.ReferenceFileIDs); err != nil {
			return err
		}
		if err := (Store{DB: tx}).ready(f); err != nil {
			return err
		}
		if f.VideoAsset {
			return tx.Exec("INSERT INTO video_asset (file_id, created_at) VALUES (?, ?)", f.ID, f.UploadedAt).Error
		}
		return nil
	})
}
func (s Store) ready(f model.File) error {
	r := s.DB.Exec(`UPDATE operations_files SET bucket_key=?,object_key=?,size_bytes=?,sha256=?,metadata_json=?,uploaded_at=?,updated_at=? WHERE id=? AND uploaded_at IS NULL`, f.BucketKey, f.ObjectKey, f.SizeBytes, f.SHA256, f.MetadataJSON, f.UploadedAt, f.UpdatedAt, f.ID)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return ErrNotFound
	}
	return nil
}
func (s Store) SavedFiles(ids []int64) ([]model.File, error) {
	var rows []model.File
	err := s.DB.Where("id IN ? AND uploaded_at IS NOT NULL AND deleted_at IS NULL", ids).Find(&rows).Error
	return rows, err
}
func (s Store) Find(id int64) (model.File, error) {
	var f model.File
	err := s.DB.Where("id=? AND uploaded_at IS NOT NULL", id).First(&f).Error
	return f, missing(err)
}
func (s Store) FindToken(token string) (model.File, error) {
	var f model.File
	err := s.DB.Where("resource_token=? AND uploaded_at IS NOT NULL", token).First(&f).Error
	return f, missing(err)
}
func (s Store) Rename(id int64, name string) error {
	return s.DB.Exec(`UPDATE operations_files SET name=?,updated_at=? WHERE id=? AND uploaded_at IS NOT NULL AND deleted_at IS NULL`, name, time.Now(), id).Error
}

// BeginDelete serializes reference creation and deletion on the file row.
func (s Store) BeginDelete(id int64) error {
	_, err := s.beginDelete(id, nil)
	return err
}

func (s Store) beginDelete(id int64, cutoff *time.Time) (model.File, error) {
	var f model.File
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		query := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND NOT original_removal_pending AND reclaimed_object_key IS NULL", id)
		if cutoff == nil {
			query = query.Where("uploaded_at IS NOT NULL")
		} else {
			query = abandonedCovers(query, *cutoff)
		}
		if err := query.First(&f).Error; err != nil {
			return missing(err)
		}
		if f.DeletedAt != nil {
			return nil
		}
		if err := (Store{DB: tx, CheckReferences: s.CheckReferences}).References(id); err != nil {
			return err
		}
		now := time.Now().UTC()
		f.DeletedAt = &now
		return tx.Model(&model.File{}).Where("id=?", id).UpdateColumn("deleted_at", now).Error
	})
	return f, err
}

// References is also used for the read-only deletion dialog. BeginDelete repeats
// the checks while holding the file row lock before marking deletion.
func (s Store) References(id int64) error {
	registered, err := VideoRegistered(s.DB, id)
	if err != nil {
		return err
	}
	if registered {
		return &ReferenceError{Reason: "视频库"}
	}
	if s.CheckReferences == nil {
		return errors.New("file reference checker is not configured")
	}
	return s.CheckReferences(s.DB, id)
}

func (s Store) Delete(id int64) error {
	return s.DB.Exec(`DELETE FROM operations_files WHERE id=? AND deleted_at IS NOT NULL`, id).Error
}

// LockAvailable is called in the reference writer's transaction, before saving IDs.
func LockAvailable(tx *gorm.DB, ids []int64) error {
	for _, id := range ids {
		var f model.File
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND uploaded_at IS NOT NULL AND deleted_at IS NULL AND object_key<>'' AND NOT original_removal_pending", id).First(&f).Error; err != nil {
			return missing(err)
		}
	}
	return nil
}
func (s Store) List(scope model.Scope, directory model.Directory, kind, search string, page, size int) ([]model.File, int64, error) {
	q := s.DB.Table("operations_files f").Where("f.uploaded_at IS NOT NULL AND f.object_key<>'' AND NOT f.original_removal_pending")
	if directory.ID == "video-library" {
		q = q.Joins("JOIN video_asset v ON v.file_id=f.id").Where("f.deleted_at IS NULL")
		if directory.Aspect != "" {
			op := map[media.Aspect]string{media.AspectLandscape: ">", media.AspectPortrait: "<", media.AspectSquare: "="}[directory.Aspect]
			q = q.Where("f.metadata_json->'$.width' " + op + " f.metadata_json->'$.height'")
		}
		if directory.FilterTeam > 0 {
			q = q.Where("f.team_id=?", directory.FilterTeam)
		}
	} else if directory.Prefix != "" {
		q = q.Where("f.bucket_key<>'' AND f.object_key LIKE ?", directory.Prefix+"%")
	}
	if !scope.All {
		if scope.OwnerID > 0 {
			q = q.Where("f.owner_id=?", scope.OwnerID)
		} else if scope.TeamID > 0 {
			q = q.Where("f.team_id=?", scope.TeamID)
		} else {
			q = q.Where("1=0")
		}
	}
	if kind != "" {
		q = q.Where("f.type=?", kind)
	}
	if search != "" {
		q = q.Where("(f.name LIKE ? OR CAST(f.id AS CHAR)=?)", "%"+search+"%", search)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.File
	err := q.Select("f.*,COALESCE(NULLIF(u.nickname,''),u.username,'') AS owner_name,COALESCE(t.name,'') AS team_name").Joins("LEFT JOIN users u ON u.id=f.owner_id").Joins("LEFT JOIN operation_teams t ON t.id=f.team_id").Order("f.created_at DESC,f.id DESC").Offset((page - 1) * size).Limit(size).Scan(&items).Error
	return items, total, err
}
func missing(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}
