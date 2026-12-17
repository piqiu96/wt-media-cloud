package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/compose"
	"gorm.io/gorm"
)

// MaterialCoverPrefix stores 320px WebP list thumbnails (~10-20KB) for
// discovered materials. These thumbnails are strictly for fast UI display;
// composition and publishing must never upscale them as HD covers.
const MaterialCoverPrefix = "media-ku/material-cover/"

// StorageLifecycle coordinates asynchronous material cover thumbnail syncing
// and time-based OSS retention GC for system-fetched/generated assets.
//
// Red line: image library, video library, user-uploaded files, cover templates,
// and video slices are NEVER touched by this lifecycle sweep.
type StorageLifecycle struct {
	DB                 *gorm.DB
	Store              storage.Store
	Bucket             string
	UnusedMaterialDays int
	PublishedVideoDays int
	DownloadThumbnail  func(context.Context, string) ([]byte, error)
	SkipCoverSource    func(int64) bool
	OnCoverResult      func(int64, error) bool
}

func wiredStorageLifecycle() *StorageLifecycle {
	cfg := config.Get().Storage.ObjectStorage
	return &StorageLifecycle{
		DB:                 database.DB(),
		Store:              storage.Get(),
		Bucket:             cfg.Bucket,
		UnusedMaterialDays: cfg.EffectiveUnusedMaterialRetentionDays(),
		PublishedVideoDays: cfg.EffectivePublishedVideoRetentionDays(),
		DownloadThumbnail:  compose.DownloadMaterialCoverThumbnail,
	}
}

// MaterialCoverSweep asynchronously downloads external discovered covers,
// converts them to 320px WebP thumbnails, and stores them under wt-media.
func MaterialCoverSweep() func(context.Context) error {
	var cursor int64
	retryAt := make(map[int64]time.Time)
	failCount := make(map[int64]int)
	return func(ctx context.Context) error {
		if !storage.Configured() {
			return nil
		}
		lc := wiredStorageLifecycle()
		now := time.Now().UTC()
		lc.SkipCoverSource = func(id int64) bool {
			until, ok := retryAt[id]
			return ok && until.After(now)
		}
		lc.OnCoverResult = func(id int64, err error) bool {
			if err == nil {
				delete(retryAt, id)
				delete(failCount, id)
				return false
			}
			n := failCount[id] + 1
			failCount[id] = n
			if !errors.Is(err, compose.ErrGuideTemporary) {
				// 永久性地址失效（HTTP 403/404 或非公网 HTTPS），退避 24h 且仅首次记录告警。
				retryAt[id] = now.Add(24 * time.Hour)
				return n == 1
			}
			backoff := 5 * time.Minute
			switch {
			case n >= 4:
				backoff = 12 * time.Hour
			case n == 3:
				backoff = 2 * time.Hour
			case n == 2:
				backoff = 30 * time.Minute
			}
			retryAt[id] = now.Add(backoff)
			return n == 1
		}
		nextCursor, err := lc.SyncMaterialCoversBatch(ctx, cursor, 8, now)
		cursor = nextCursor
		return err
	}
}

// StorageRetentionSweep enforces OSS retention windows for unused discovered
// materials (>30d) and published/archived composed outputs (>90d).
func StorageRetentionSweep() func(context.Context) error {
	return func(ctx context.Context) error {
		if !storage.Configured() {
			return nil
		}
		lc := wiredStorageLifecycle()
		now := time.Now().UTC()
		errUnused := lc.ReclaimUnusedMaterials(ctx, now, 32)
		errOutputs := lc.ReclaimPublishedOutputs(ctx, now, 32)
		return errors.Join(errUnused, errOutputs)
	}
}

type pendingCoverRow struct {
	ID       int64  `gorm:"column:id"`
	CoverURL string `gorm:"column:cover_url"`
}

func (l *StorageLifecycle) SyncMaterialCoversBatch(ctx context.Context, cursor int64, limit int, now time.Time) (int64, error) {
	if l.DB == nil || l.Store == nil || limit <= 0 {
		return cursor, nil
	}
	download := l.DownloadThumbnail
	if download == nil {
		download = compose.DownloadMaterialCoverThumbnail
	}
	var rows []pendingCoverRow
	err := l.DB.WithContext(ctx).Raw(`
		SELECT id, cover_url
		FROM source_contents
		WHERE id > ?
		  AND cover_url IS NOT NULL
		  AND cover_url <> ''
		  AND cover_thumbnail_key = ''
		  AND status <> 'ignored'
		ORDER BY id ASC
		LIMIT ?`, cursor, limit).Scan(&rows).Error
	if err != nil {
		return cursor, err
	}
	if len(rows) == 0 {
		return 0, nil
	}
	var failures error
	next := cursor
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return next, err
		}
		next = row.ID
		if l.SkipCoverSource != nil && l.SkipCoverSource(row.ID) {
			continue
		}
		data, err := download(ctx, row.CoverURL)
		if err != nil {
			shouldLog := true
			if l.OnCoverResult != nil {
				shouldLog = l.OnCoverResult(row.ID, err)
			}
			if shouldLog {
				failures = errors.Join(failures, fmt.Errorf("material cover source %d: %w", row.ID, err))
			}
			continue
		}
		if l.OnCoverResult != nil {
			l.OnCoverResult(row.ID, nil)
		}
		sum := sha256.Sum256(data)
		key := MaterialCoverPrefix + strconv.FormatInt(row.ID, 10) + "_" + hex.EncodeToString(sum[:6]) + ".webp"
		ref, err := storage.Reference(l.Store, key)
		if err != nil {
			failures = errors.Join(failures, fmt.Errorf("material cover ref %d: %w", row.ID, err))
			continue
		}
		putCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		putErr := l.Store.Put(putCtx, ref, bytes.NewReader(data), int64(len(data)), "image/webp")
		cancel()
		if putErr != nil {
			failures = errors.Join(failures, fmt.Errorf("material cover upload %d: %w", row.ID, putErr))
			continue
		}
		if err := l.DB.WithContext(ctx).Exec(
			`UPDATE source_contents SET cover_thumbnail_key = ?, cover_thumbnail_synced_at = ? WHERE id = ? AND cover_thumbnail_key = ''`,
			key, now, row.ID,
		).Error; err != nil {
			failures = errors.Join(failures, fmt.Errorf("material cover save %d: %w", row.ID, err))
		}
	}
	return next, failures
}

type unusedMaterialRow struct {
	MaterialID        int64  `gorm:"column:material_id"`
	SourceContentID   int64  `gorm:"column:source_content_id"`
	SourceObjectKey   string `gorm:"column:source_object_key"`
	CoverThumbnailKey string `gorm:"column:cover_thumbnail_key"`
}

// ReclaimUnusedMaterials removes OSS video & cover thumbnail objects for
// discovered materials older than UnusedMaterialDays that have never been used
// in any compose task, composite output, or active file transfer.
func (l *StorageLifecycle) ReclaimUnusedMaterials(ctx context.Context, now time.Time, limit int) error {
	if l.DB == nil || l.Store == nil || limit <= 0 {
		return nil
	}
	days := l.UnusedMaterialDays
	if days <= 0 {
		days = 30
	}
	cutoff := now.AddDate(0, 0, -days)
	var rows []unusedMaterialRow
	err := l.DB.WithContext(ctx).Raw(`
		SELECT m.id AS material_id,
		       m.source_content_id,
		       COALESCE(m.source_object_key, '') AS source_object_key,
		       COALESCE(s.cover_thumbnail_key, '') AS cover_thumbnail_key
		FROM materials m
		JOIN source_contents s ON s.id = m.source_content_id
		WHERE m.oss_reclaimed_at IS NULL
		  AND m.created_at < ?
		  AND s.source_type <> 'upload'
		  AND (COALESCE(m.source_object_key, '') <> '' OR COALESCE(s.cover_thumbnail_key, '') <> '')
		  AND NOT EXISTS (SELECT 1 FROM compose_tasks ct WHERE ct.material_id = m.id)
		  AND NOT EXISTS (SELECT 1 FROM composite_outputs co WHERE co.material_id = m.id)
		  AND NOT EXISTS (
		      SELECT 1 FROM file_transfer_tasks ft
		      WHERE ft.asset_type = 'material' AND ft.asset_id = m.id
		        AND ft.status IN ('pending', 'queued', 'running', 'waiting_dependency')
		  )
		ORDER BY m.id ASC
		LIMIT ?`, cutoff, limit).Scan(&rows).Error
	if err != nil {
		return err
	}
	var failures error
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if row.SourceObjectKey != "" {
			if err := l.removeObject(ctx, row.SourceObjectKey); err != nil {
				failures = errors.Join(failures, fmt.Errorf("reclaim unused material %d video: %w", row.MaterialID, err))
				continue
			}
		}
		if row.CoverThumbnailKey != "" {
			if err := l.removeKey(ctx, row.CoverThumbnailKey); err != nil {
				failures = errors.Join(failures, fmt.Errorf("reclaim unused material %d cover: %w", row.MaterialID, err))
				continue
			}
			_ = l.DB.WithContext(ctx).Exec(`UPDATE source_contents SET cover_thumbnail_key = '' WHERE id = ?`, row.SourceContentID).Error
		}
		if err := l.DB.WithContext(ctx).Exec(
			`UPDATE materials SET source_object_key = NULL, video_status = 'not_downloaded', oss_reclaimed_at = ?, updated_at = ? WHERE id = ? AND oss_reclaimed_at IS NULL`,
			now, now, row.MaterialID,
		).Error; err != nil {
			failures = errors.Join(failures, fmt.Errorf("mark unused material %d reclaimed: %w", row.MaterialID, err))
		}
	}
	return failures
}

type publishedOutputRow struct {
	OutputID   int64  `gorm:"column:output_id"`
	MaterialID int64  `gorm:"column:material_id"`
	ObjectKey  string `gorm:"column:object_key"`
}

// ReclaimPublishedOutputs deletes OSS video blobs for settled/published
// composite outputs older than PublishedVideoDays while keeping database rows,
// metrics, works, and cover thumbnails intact. When all outputs of a discovered
// material have been reclaimed and no compose/transfer task is active, the
// discovered source video is reclaimed as well.
func (l *StorageLifecycle) ReclaimPublishedOutputs(ctx context.Context, now time.Time, limit int) error {
	if l.DB == nil || l.Store == nil || limit <= 0 {
		return nil
	}
	days := l.PublishedVideoDays
	if days <= 0 {
		days = 90
	}
	cutoff := now.AddDate(0, 0, -days)
	var rows []publishedOutputRow
	err := l.DB.WithContext(ctx).Raw(`
		SELECT co.id AS output_id, co.material_id, co.object_key
		FROM composite_outputs co
		WHERE co.video_reclaimed_at IS NULL
		  AND co.object_key <> ''
		  AND co.created_at < ?
		  AND EXISTS (
		      SELECT 1 FROM publication_task pt
		      WHERE pt.composite_output_id = co.id
		        AND pt.status IN ('published', 'cancelled', 'abandoned')
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM publication_task pt
		      WHERE pt.composite_output_id = co.id
		        AND pt.status NOT IN ('published', 'cancelled', 'abandoned')
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM file_transfer_tasks ft
		      WHERE ft.asset_type = 'composite_output' AND ft.asset_id = co.id
		        AND ft.status IN ('pending', 'queued', 'running', 'waiting_dependency')
		  )
		ORDER BY co.id ASC
		LIMIT ?`, cutoff, limit).Scan(&rows).Error
	if err != nil {
		return err
	}
	var failures error
	reclaimedMaterials := map[int64]struct{}{}
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := l.removeObject(ctx, row.ObjectKey); err != nil {
			failures = errors.Join(failures, fmt.Errorf("reclaim output %d video: %w", row.OutputID, err))
			continue
		}
		if err := l.DB.WithContext(ctx).Exec(
			`UPDATE composite_outputs SET object_key = '', video_reclaimed_at = ?, updated_at = ? WHERE id = ? AND video_reclaimed_at IS NULL`,
			now, now, row.OutputID,
		).Error; err != nil {
			failures = errors.Join(failures, fmt.Errorf("mark output %d reclaimed: %w", row.OutputID, err))
			continue
		}
		if row.MaterialID > 0 {
			reclaimedMaterials[row.MaterialID] = struct{}{}
		}
	}
	for materialID := range reclaimedMaterials {
		if err := l.reclaimRetiredMaterialSource(ctx, materialID, now); err != nil {
			failures = errors.Join(failures, fmt.Errorf("reclaim material %d retired source: %w", materialID, err))
		}
	}
	return failures
}

func (l *StorageLifecycle) reclaimRetiredMaterialSource(ctx context.Context, materialID int64, now time.Time) error {
	var row struct {
		SourceObjectKey string `gorm:"column:source_object_key"`
	}
	err := l.DB.WithContext(ctx).Raw(`
		SELECT COALESCE(m.source_object_key, '') AS source_object_key
		FROM materials m
		JOIN source_contents s ON s.id = m.source_content_id
		WHERE m.id = ?
		  AND m.oss_reclaimed_at IS NULL
		  AND s.source_type <> 'upload'
		  AND COALESCE(m.source_object_key, '') <> ''
		  AND NOT EXISTS (
		      SELECT 1 FROM composite_outputs co
		      WHERE co.material_id = m.id AND co.video_reclaimed_at IS NULL AND co.object_key <> ''
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM compose_tasks ct
		      WHERE ct.material_id = m.id AND ct.status IN ('pending', 'queued', 'running')
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM file_transfer_tasks ft
		      WHERE ft.asset_type = 'material' AND ft.asset_id = m.id
		        AND ft.status IN ('pending', 'queued', 'running', 'waiting_dependency')
		  )
		LIMIT 1`, materialID).Scan(&row).Error
	if err != nil || row.SourceObjectKey == "" {
		return err
	}
	if err := l.removeObject(ctx, row.SourceObjectKey); err != nil {
		return err
	}
	return l.DB.WithContext(ctx).Exec(
		`UPDATE materials SET source_object_key = NULL, video_status = 'not_downloaded', oss_reclaimed_at = ?, updated_at = ? WHERE id = ? AND oss_reclaimed_at IS NULL`,
		now, now, materialID,
	).Error
}

func (l *StorageLifecycle) removeObject(ctx context.Context, location string) error {
	removeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	err := l.Store.Remove(removeCtx, location)
	if errors.Is(err, storage.ErrObjectNotFound) {
		return nil
	}
	return err
}

func (l *StorageLifecycle) removeKey(ctx context.Context, key string) error {
	trimmed := strings.TrimPrefix(strings.TrimSpace(key), "/")
	if trimmed == "" {
		return nil
	}
	ref, err := storage.Reference(l.Store, trimmed)
	if err != nil {
		if l.Bucket != "" {
			ref = "s3://" + l.Bucket + "/" + trimmed
		} else {
			return err
		}
	}
	return l.removeObject(ctx, ref)
}
