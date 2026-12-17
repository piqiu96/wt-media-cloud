package repository_test

import (
	"errors"
	"testing"

	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	filerepo "github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	"gorm.io/gorm"
)

func TestLiveFileLocationsAndVideoLibrary(t *testing.T) {
	db := isolated(t)
	for _, id := range []int64{103, 104} {
		seedFile(t, db, id, 640, 360)
	}
	seed := []struct {
		id                int64
		owner             int
		bucket, key, kind string
	}{
		{103, 1, "fixture-bucket", filemodel.UploadPrefix + "video/103_clip.mp4", "video"},
		{104, 2, "fixture-bucket", filemodel.UploadPrefix + "video/104_clip.mp4", "video"},
	}
	for _, f := range seed {
		if err := db.Exec("UPDATE operations_files SET owner_id=?, name='clip', bucket_key=?, object_key=?, type=? WHERE id=?", f.owner, f.bucket, f.key, f.kind, f.id).Error; err != nil {
			t.Fatal(err)
		}
	}
	s := filerepo.Store{DB: db, CheckReferences: func(*gorm.DB, int64) error { return nil }}
	scope := filemodel.Scope{OwnerID: 1}
	rows, total, err := s.List(scope, filemodel.Directory{ID: "upload", Prefix: filemodel.UploadPrefix}, "", "clip", 1, 20)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].ID != 103 {
		t.Fatalf("upload directory mixed history or owners: %v %d %v", rows, total, err)
	}
	if err := db.Exec("INSERT INTO video_asset(file_id,created_at) VALUES(103,NOW())").Error; err != nil {
		t.Fatal(err)
	}
	rows, total, err = s.List(scope, filemodel.Directory{ID: "video-library"}, "video", "", 1, 20)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].ID != 103 {
		t.Fatalf("video library duplicated original or registration: %v %d %v", rows, total, err)
	}
	if err := s.BeginDelete(103); !errors.Is(err, filerepo.ErrInUse) {
		t.Fatalf("registered file can be deleted: %v", err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		return files.LockTeamVideos(tx, 20, []int64{103}, "landscape")
	}); !errors.Is(err, files.ErrForbidden) {
		t.Fatalf("accepted video from another team: %v", err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		return files.LockTeamVideos(tx, 10, []int64{104}, "landscape")
	}); !errors.Is(err, files.ErrInvalid) {
		t.Fatalf("accepted unregistered video: %v", err)
	}
	blocked := filerepo.Store{DB: db, CheckReferences: func(*gorm.DB, int64) error { return files.ErrInUse }}
	if err := blocked.BeginVideoDelete(103); !errors.Is(err, files.ErrInUse) {
		t.Fatalf("referenced video deletion: %v", err)
	}
	if err := s.BeginVideoDelete(103); err != nil {
		t.Fatal(err)
	}
	f, err := s.Find(103)
	if err != nil || f.DeletedAt == nil || f.ObjectKey != seed[0].key {
		t.Fatalf("missing deletion fence: %+v %v", f, err)
	}
}
