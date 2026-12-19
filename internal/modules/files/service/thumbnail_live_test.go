package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"testing"
	"time"

	mysql "github.com/go-sql-driver/mysql"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database/migration"
	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"golang.org/x/image/webp"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type lifecycleObjects struct {
	memoryObjects
}

func (s *lifecycleObjects) Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error {
	if contentType != "image/webp" {
		return fmt.Errorf("unexpected thumbnail content type %q", contentType)
	}
	return s.PutImmutable(ctx, key, reader, size, contentType, "")
}

func (s *lifecycleObjects) Stat(ctx context.Context, key string) (storage.ObjectInfo, error) {
	info, err := s.memoryObjects.Stat(ctx, key)
	if err == nil && bytes.HasSuffix([]byte(key), []byte(".webp")) {
		info.ContentType = "image/webp"
		info.ETag = storage.DigestOf([]byte(s.contents[key]))
	}
	return info, err
}

func TestLivePublicationThumbnailReplacementAndOriginalReclaim(t *testing.T) {
	if os.Getenv("WT_MEDIA_TEST_LIVE_DB") != "1" {
		t.Skip("requires local MySQL; modifies a disposable schema")
	}
	db := lifecycleDatabase(t)
	repo := repository.Store{DB: db, CheckReferences: func(*gorm.DB, int64) error { return nil }}
	objects := &lifecycleObjects{memoryObjects{contents: map[string]string{}}}
	svc := &Service{Repo: repo, Objects: objects, Bucket: "wt-media", MaxBytes: PublicationCoverMaxBytes}
	actor := identity.PublicUser{ID: 1, Role: identity.RoleOperator, Status: identity.UserStatusEnabled}
	ctx := context.Background()
	save := func(fill color.Color) model.File {
		t.Helper()
		pic := image.NewRGBA(image.Rect(0, 0, 480, 640))
		draw.Draw(pic, pic.Bounds(), image.NewUniform(fill), image.Point{}, draw.Src)
		var data bytes.Buffer
		if err := png.Encode(&data, pic); err != nil {
			t.Fatal(err)
		}
		saved, err := svc.SavePublicationArtwork(ctx, actor, "ae4dc726-c92e-419d-83ee-b97bd33850ca", "baidu-portrait", data.Bytes(), model.ImageMetadata{RenderInputHash: "hash", RenderVersion: "test", RenderInput: []byte(`{}`)})
		if err != nil {
			t.Fatal(err)
		}
		file, err := repo.Find(saved.ID)
		if err != nil {
			t.Fatal(err)
		}
		var metadata model.ImageMetadata
		if err := json.Unmarshal(file.MetadataJSON, &metadata); err != nil || metadata.Width != 480 || metadata.Height != 640 || metadata.OriginType != "publication_template" {
			t.Fatalf("stored cover metadata unavailable: %+v %v", metadata, err)
		}
		return file
	}
	generate := func(file model.File) (model.File, storage.ObjectInfo) {
		t.Helper()
		if err := svc.generateThumbnail(ctx, repo, file); err != nil {
			t.Fatal(err)
		}
		current, err := repo.Find(file.ID)
		if err != nil {
			t.Fatal(err)
		}
		info, err := svc.ThumbnailInfo(ctx, current)
		if err != nil {
			t.Fatal(err)
		}
		return current, info
	}
	original := save(color.Black)
	var invalid bytes.Buffer
	if err := png.Encode(&invalid, image.NewRGBA(image.Rect(0, 0, 411, 548))); err != nil {
		t.Fatal(err)
	}
	meta := model.ImageMetadata{RenderVersion: "test", RenderInputHash: "test", RenderInput: json.RawMessage(`{}`)}
	if _, err := svc.SavePublicationArtwork(ctx, actor, "ae4dc726-c92e-419d-83ee-b97bd33850ca", "baidu-portrait", invalid.Bytes(), meta); !errors.Is(err, ErrInvalid) {
		t.Fatalf("undersized render was not rejected: %v", err)
	}
	current, err := repo.Find(original.ID)
	if err != nil || current.ObjectKey != original.ObjectKey || current.SHA256 != original.SHA256 {
		t.Fatalf("rejected render changed the existing cover: %v", err)
	}
	if _, err := objects.Stat(ctx, original.ObjectLocation()); err != nil {
		t.Fatalf("rejected render removed the existing cover: %v", err)
	}
	_, first := generate(original)
	replacement := save(color.White)
	if replacement.ID != original.ID || replacement.ThumbnailKey != nil {
		t.Fatalf("replacement changed the file ID or kept a stale thumbnail: %+v", replacement)
	}
	if _, err := objects.Stat(ctx, original.ObjectLocation()); !errors.Is(err, storage.ErrObjectNotFound) {
		t.Fatalf("superseded original still exists: %v", err)
	}
	retained, latest := generate(replacement)
	if latest.Key == first.Key || latest.ETag == first.ETag {
		t.Fatalf("content-versioned thumbnail key/ETag should change on replacement: old=%+v new=%+v", first, latest)
	}
	if err := svc.reclaimOriginal(ctx, repo, retained, func(*gorm.DB, int64) (bool, error) { return false, nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := objects.Stat(ctx, retained.ObjectLocation()); err != nil {
		t.Fatalf("ineligible original was removed: %v", err)
	}
	if err := svc.reclaimOriginal(ctx, repo, retained, func(*gorm.DB, int64) (bool, error) { return true, nil }); err != nil {
		t.Fatal(err)
	}
	historical, err := repo.Find(retained.ID)
	if err != nil || historical.ObjectKey != "" || historical.ReclaimedObjectKey == nil {
		t.Fatalf("original state was not archived: %+v %v", historical, err)
	}
	if _, err := objects.Stat(ctx, retained.ObjectLocation()); !errors.Is(err, storage.ErrObjectNotFound) {
		t.Fatalf("original bytes still exist: %v", err)
	}
	thumb, err := svc.ThumbnailInfo(ctx, historical)
	if err != nil || thumb.ETag != latest.ETag {
		t.Fatalf("historical thumbnail changed: %+v %v", thumb, err)
	}
	body, err := svc.OpenThumbnail(ctx, thumb)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	decoded, err := webp.Decode(body)
	if err != nil || decoded.Bounds().Dy() != 320 {
		t.Fatalf("historical thumbnail cannot be decoded at expected size: %v", err)
	}
}

func TestLivePublicationAbandonedCropRemoval(t *testing.T) {
	if os.Getenv("WT_MEDIA_TEST_LIVE_DB") != "1" {
		t.Skip("requires local MySQL; modifies a disposable schema")
	}
	db := lifecycleDatabase(t)
	repo := repository.Store{DB: db, CheckReferences: func(*gorm.DB, int64) error { return nil }}
	objects := &lifecycleObjects{memoryObjects{contents: map[string]string{}}}
	svc := &Service{Repo: repo, Objects: objects, Bucket: "wt-media", MaxBytes: PublicationCoverMaxBytes}
	actor := identity.PublicUser{ID: 1, Role: identity.RoleOperator, Status: identity.UserStatusEnabled}
	ctx := t.Context()
	spec, _ := PublicationCoverSlot("baidu-portrait")
	var data bytes.Buffer
	if err := jpeg.Encode(&data, image.NewRGBA(image.Rect(0, 0, 480, 640)), nil); err != nil {
		t.Fatal(err)
	}
	file, err := svc.storeCrop(ctx, actor, spec, data.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.generateThumbnail(ctx, repo, file); err != nil {
		t.Fatal(err)
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -7)
	if ids, err := repo.AbandonedCoverIDs(ctx, 0, cutoff); err != nil || len(ids) != 0 {
		t.Fatalf("fresh crop selected: %v %v", ids, err)
	}
	if err := db.Model(&model.File{}).Where("id=?", file.ID).UpdateColumn("updated_at", cutoff.Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	if ids, err := repo.AbandonedCoverIDs(ctx, 0, cutoff); err != nil || len(ids) != 1 || ids[0] != file.ID {
		t.Fatalf("expired crop missing: %v %v", ids, err)
	}
	deleted, err := repo.BeginAbandonedCoverDelete(ctx, file.ID, cutoff)
	if err != nil || deleted.ThumbnailKey == nil {
		t.Fatalf("mark crop with thumbnail: %v", err)
	}
	if err := svc.purgeDeleted(ctx, deleted); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Unscoped().Model(&model.File{}).Where("id=?", file.ID).Count(&count).Error; err != nil || count != 0 || len(objects.contents) != 0 {
		t.Fatalf("remaining rows=%d objects=%d err=%v", count, len(objects.contents), err)
	}
}

func lifecycleDatabase(t *testing.T) *gorm.DB {
	t.Helper()
	config.MustInitializeRuntimePaths()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	c := cfg.Databases[0]
	dsn := mysql.NewConfig()
	dsn.User, dsn.Passwd, dsn.Net = c.Username, c.Password, "tcp"
	dsn.Addr, dsn.ParseTime = fmt.Sprintf("%s:%d", c.Host, c.Port), true
	settings := &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)}
	root, err := gorm.Open(gormmysql.Open(dsn.FormatDSN()), settings)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("wt_files_test_%d", time.Now().UnixNano())
	if err := root.Exec("CREATE DATABASE " + schema + " CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Exec("DROP DATABASE " + schema).Error; err != nil {
			t.Error(err)
		}
		sql, _ := root.DB()
		sql.Close()
	})
	dsn.DBName = schema
	db, err := gorm.Open(gormmysql.Open(dsn.FormatDSN()), settings)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sql, _ := db.DB(); sql.Close() })
	all, err := migration.LoadDir(config.GetRuntimePaths().Migrations)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migration.Apply(context.Background(), db, all); err != nil {
		t.Fatal(err)
	}
	return db
}
