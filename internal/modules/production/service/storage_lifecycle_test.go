package service

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type fakeLifecycleStore struct {
	puts    map[string][]byte
	removed []string
}

func (f *fakeLifecycleStore) Reference(key string) (string, error) {
	return (&url.URL{Scheme: "s3", Host: "wt-media", Path: "/" + strings.TrimPrefix(key, "/")}).String(), nil
}
func (f *fakeLifecycleStore) Put(_ context.Context, key string, body io.Reader, _ int64, _ string) error {
	if f.puts == nil {
		f.puts = map[string][]byte{}
	}
	b, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	f.puts[key] = b
	return nil
}
func (f *fakeLifecycleStore) Open(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("unused")
}
func (f *fakeLifecycleStore) Stat(context.Context, string) (storage.ObjectInfo, error) {
	return storage.ObjectInfo{}, storage.ErrObjectNotFound
}
func (f *fakeLifecycleStore) Remove(_ context.Context, key string) error {
	f.removed = append(f.removed, key)
	return nil
}
func (f *fakeLifecycleStore) Copy(context.Context, string, string) error {
	return errors.New("unused")
}
func (f *fakeLifecycleStore) PresignGet(context.Context, string, time.Duration) (storage.Grant, error) {
	return storage.Grant{}, errors.New("unused")
}

func openMockGorm(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	db, err := gorm.Open(gormmysql.New(gormmysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

func TestSyncMaterialCoversBatchUploadsWebPThumbnail(t *testing.T) {
	db, mock := openMockGorm(t)
	store := &fakeLifecycleStore{}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	img.Set(0, 0, color.Black)
	var sample bytes.Buffer
	_ = png.Encode(&sample, img)

	mock.ExpectQuery(`SELECT id, cover_url\s+FROM source_contents`).
		WithArgs(int64(0), 8).
		WillReturnRows(sqlmock.NewRows([]string{"id", "cover_url"}).AddRow(int64(42), "https://cdn.example/cover.jpg"))
	mock.ExpectExec(`UPDATE source_contents SET cover_thumbnail_key = \?, cover_thumbnail_synced_at = \? WHERE id = \? AND cover_thumbnail_key = ''`).
		WithArgs(sqlmock.AnyArg(), now, int64(42)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	lc := &StorageLifecycle{
		DB:     db,
		Store:  store,
		Bucket: "wt-media",
		DownloadThumbnail: func(context.Context, string) ([]byte, error) {
			return sample.Bytes(), nil
		},
	}
	next, err := lc.SyncMaterialCoversBatch(context.Background(), 0, 8, now)
	if err != nil {
		t.Fatalf("SyncMaterialCoversBatch failed: %v", err)
	}
	if next != 42 {
		t.Fatalf("next cursor = %d, want 42", next)
	}
	if len(store.puts) != 1 {
		t.Fatalf("expected 1 uploaded thumbnail, got %d", len(store.puts))
	}
	for k := range store.puts {
		if !strings.HasPrefix(k, "s3://wt-media/media-ku/material-cover/42_") || !strings.HasSuffix(k, ".webp") {
			t.Fatalf("unexpected thumbnail object location: %q", k)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReclaimUnusedMaterialsRemovesVideoAndCoverAndMarksReclaimed(t *testing.T) {
	db, mock := openMockGorm(t)
	store := &fakeLifecycleStore{}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	cutoff := now.AddDate(0, 0, -30)

	// Query strictly excludes s.source_type = 'upload' and referenced materials.
	mock.ExpectQuery(`SELECT m\.id AS material_id[\s\S]+s\.source_type <> 'upload'`).
		WithArgs(cutoff, 10).
		WillReturnRows(sqlmock.NewRows([]string{"material_id", "source_content_id", "source_object_key", "cover_thumbnail_key"}).
			AddRow(int64(101), int64(201), "s3://wt-media/materials/101/source.mp4", "media-ku/material-cover/201_abcdef123456.webp"))
	mock.ExpectExec(`UPDATE source_contents SET cover_thumbnail_key = '' WHERE id = \?`).
		WithArgs(int64(201)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE materials SET source_object_key = NULL, video_status = 'not_downloaded', oss_reclaimed_at = \?, updated_at = \? WHERE id = \? AND oss_reclaimed_at IS NULL`).
		WithArgs(now, now, int64(101)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	lc := &StorageLifecycle{DB: db, Store: store, Bucket: "wt-media", UnusedMaterialDays: 30}
	if err := lc.ReclaimUnusedMaterials(context.Background(), now, 10); err != nil {
		t.Fatalf("ReclaimUnusedMaterials failed: %v", err)
	}
	if len(store.removed) != 2 {
		t.Fatalf("expected 2 OSS removals (video + cover), got %v", store.removed)
	}
	if store.removed[0] != "s3://wt-media/materials/101/source.mp4" || store.removed[1] != "s3://wt-media/media-ku/material-cover/201_abcdef123456.webp" {
		t.Fatalf("unexpected removed locations: %v", store.removed)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestReclaimPublishedOutputsRemovesVideoAndRetiredSource(t *testing.T) {
	db, mock := openMockGorm(t)
	store := &fakeLifecycleStore{}
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	cutoff := now.AddDate(0, 0, -90)

	mock.ExpectQuery(`SELECT co\.id AS output_id, co\.material_id, co\.object_key\s+FROM composite_outputs co`).
		WithArgs(cutoff, 10).
		WillReturnRows(sqlmock.NewRows([]string{"output_id", "material_id", "object_key"}).
			AddRow(int64(301), int64(101), "s3://wt-media/compose-outputs/301/final.mp4"))
	mock.ExpectExec(`UPDATE composite_outputs SET object_key = '', video_reclaimed_at = \?, updated_at = \? WHERE id = \? AND video_reclaimed_at IS NULL`).
		WithArgs(now, now, int64(301)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT COALESCE\(m\.source_object_key, ''\) AS source_object_key`).
		WithArgs(int64(101)).
		WillReturnRows(sqlmock.NewRows([]string{"source_object_key"}).AddRow("s3://wt-media/materials/101/source.mp4"))
	mock.ExpectExec(`UPDATE materials SET source_object_key = NULL, video_status = 'not_downloaded', oss_reclaimed_at = \?, updated_at = \? WHERE id = \? AND oss_reclaimed_at IS NULL`).
		WithArgs(now, now, int64(101)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	lc := &StorageLifecycle{DB: db, Store: store, Bucket: "wt-media", PublishedVideoDays: 90}
	if err := lc.ReclaimPublishedOutputs(context.Background(), now, 10); err != nil {
		t.Fatalf("ReclaimPublishedOutputs failed: %v", err)
	}
	if len(store.removed) != 2 || store.removed[0] != "s3://wt-media/compose-outputs/301/final.mp4" || store.removed[1] != "s3://wt-media/materials/101/source.mp4" {
		t.Fatalf("unexpected removed locations: %v", store.removed)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRetentionConfigDefaults(t *testing.T) {
	var cfg config.ObjectStorageConfig
	if cfg.EffectiveImageCacheMaxAge() != 259200 {
		t.Fatalf("default cache max-age = %d", cfg.EffectiveImageCacheMaxAge())
	}
	if cfg.EffectiveUnusedMaterialRetentionDays() != 30 {
		t.Fatalf("default unused material retention = %d", cfg.EffectiveUnusedMaterialRetentionDays())
	}
	if cfg.EffectivePublishedVideoRetentionDays() != 90 {
		t.Fatalf("default published video retention = %d", cfg.EffectivePublishedVideoRetentionDays())
	}
	if cfg.EffectiveGeneratedCoverOriginalRetentionDays() != 90 {
		t.Fatalf("default generated cover retention = %d", cfg.EffectiveGeneratedCoverOriginalRetentionDays())
	}
}

func TestSyncMaterialCoversBatchSkipsBackedOffSources(t *testing.T) {
	db, mock := openMockGorm(t)
	now := time.Date(2026, 12, 13, 2, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`SELECT id, cover_url\s+FROM source_contents`).
		WithArgs(int64(0), 8).
		WillReturnRows(sqlmock.NewRows([]string{"id", "cover_url"}).
			AddRow(int64(1047), "https://expired.example/a.jpg").
			AddRow(int64(1048), "https://expired.example/b.jpg"))

	called := 0
	lc := &StorageLifecycle{
		DB:    db,
		Store: &fakeLifecycleStore{},
		DownloadThumbnail: func(context.Context, string) ([]byte, error) {
			called++
			return nil, errors.New("guide download failed; endpoint is not public HTTPS")
		},
		SkipCoverSource: func(id int64) bool { return id == 1047 },
		OnCoverResult:   func(id int64, err error) bool { return false },
	}
	next, err := lc.SyncMaterialCoversBatch(context.Background(), 0, 8, now)
	if err != nil {
		t.Fatalf("expected silenced backed-off error, got %v", err)
	}
	if next != 1048 || called != 1 {
		t.Fatalf("expected next=1048 called=1, got next=%d called=%d", next, called)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
