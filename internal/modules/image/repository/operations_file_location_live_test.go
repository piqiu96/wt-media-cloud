package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	filerepo "github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	"gorm.io/gorm"
)

func TestLiveFileLocationsAndVideoLibrary(t *testing.T) {
	db := isolated(t)
	for _, id := range []int64{101, 102, 103, 104} {
		seedFile(t, db, id, 640, 360)
	}
	seed := []struct {
		id                int64
		owner             int
		bucket, key, kind string
	}{
		{101, 1, "", "s3://wt-media/file-ku/files/old_%E4%B8%AD%25.png", "image"},
		{102, 1, "", "old-bare.png", "image"},
		{103, 1, "wt-media", filemodel.UploadPrefix + "video/103_clip.mp4", "video"},
		{104, 2, "wt-media", filemodel.UploadPrefix + "video/104_clip.mp4", "video"},
	}
	for _, f := range seed {
		if err := db.Exec("UPDATE operations_files SET owner_id=?, name='clip', bucket_key=?, object_key=?, type=? WHERE id=?", f.owner, f.bucket, f.key, f.kind, f.id).Error; err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.ObjectStorageConfig{Bucket: "wt-media", LegacyBucket: "data", LegacyPrefix: "wt_media/dev/"}
	for range 2 {
		if err := filerepo.BackfillLocations(context.Background(), db, cfg); err != nil {
			t.Fatal(err)
		}
	}
	s := filerepo.Store{DB: db, CheckReferences: func(*gorm.DB, int64) error { return nil }}
	old, err := s.Find(101)
	if err != nil || old.BucketKey != "wt-media" || old.ObjectKey != "file-ku/files/old_中%.png" || old.ObjectLocation() != seed[0].key {
		t.Fatalf("legacy path changed: %+v %v", old, err)
	}
	before, _ := storage.PublicObjectURL("https://bucket.example", cfg.Bucket, seed[0].key)
	after, _ := storage.PublicObjectURL("https://bucket.example", cfg.Bucket, old.ObjectLocation())
	if before != after || before == "" {
		t.Fatalf("legacy public link changed: %q %q", before, after)
	}
	bare, err := s.Find(102)
	if err != nil || bare.BucketKey != "data" || bare.ObjectKey != "wt_media/dev/old-bare.png" {
		t.Fatalf("legacy bare key changed: %+v %v", bare, err)
	}
	scope := filemodel.Scope{OwnerID: 1}
	rows, total, err := s.List(scope, filemodel.Directory{ID: "upload", Prefix: filemodel.UploadPrefix}, "", "clip", 1, 20)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].ID != 103 {
		t.Fatalf("upload directory mixed history or owners: %v %d %v", rows, total, err)
	}
	rows, total, err = s.List(scope, filemodel.Directory{ID: "history"}, "", "101", 1, 20)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].ID != 101 {
		t.Fatalf("history ID filtering: %v %d %v", rows, total, err)
	}
	for range 2 {
		if err := s.RegisterVideo(103); err != nil {
			t.Fatal(err)
		}
	}
	rows, total, err = s.List(scope, filemodel.Directory{ID: "video-library"}, "video", "", 1, 20)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].ID != 103 {
		t.Fatalf("video library duplicated original or registration: %v %d %v", rows, total, err)
	}
	if err := s.BeginDelete(103); !errors.Is(err, filerepo.ErrInUse) {
		t.Fatalf("registered file can be deleted: %v", err)
	}
	if err := s.UnregisterVideo(103); err != nil {
		t.Fatal(err)
	}
	f, err := s.Find(103)
	if err != nil || f.DeletedAt != nil || f.ObjectKey != seed[2].key {
		t.Fatalf("removing registration changed file: %+v %v", f, err)
	}
}
