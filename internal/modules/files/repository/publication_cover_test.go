package repository

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func coverStore(t *testing.T) (Store, sqlmock.Sqlmock) {
	t.Helper()
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Close()
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: conn, SkipInitializeWithVersion: true}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	return Store{DB: db, CheckReferences: func(*gorm.DB, int64) error { return nil }}, mock
}

func TestCoverMetadataChangeKeepsCurrentObject(t *testing.T) {
	store, mock := coverStore(t)
	slot := "crop"
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO .*operations_files").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT .*operations_files.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id", "uploaded_at", "sha256", "bucket_key", "object_key", "metadata_json"}).AddRow(7, time.Now(), "same", "bucket", "cover.png", []byte(`{"render_input_hash":"old"}`)))
	mock.ExpectQuery("SELECT .*video_asset").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec("UPDATE operations_files").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM .*operations_file_replaced_objects.*file_id=.*location=").WithArgs(7, "s3://bucket/cover.png").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	_, obsolete, err := store.SavePublicationCover(t.Context(), model.File{PublicationCoverSlot: &slot}, "same", model.ImageMetadata{RenderInputHash: "new"}, func(file model.File) (model.File, error) {
		file.MetadataJSON = []byte(`{"render_input_hash":"new"}`)
		return file, nil
	})
	if err != nil || obsolete.Location != "" || obsolete.ID != 0 {
		t.Fatal(obsolete, err)
	}
}

func TestSweepAfterCoverRollback(t *testing.T) {
	for _, queued := range []bool{false, true} {
		store, mock := coverStore(t)
		item := ReplacedObject{ID: 12, FileID: 7, Location: "s3://bucket/cover.png"}
		mock.ExpectBegin()
		mock.ExpectQuery("SELECT .*operations_files.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
		rows := sqlmock.NewRows([]string{"id", "file_id", "location"})
		if queued {
			rows.AddRow(12, 7, item.Location)
		}
		mock.ExpectQuery("SELECT .*operations_file_replaced_objects.*FOR UPDATE").WillReturnRows(rows)
		if queued {
			mock.ExpectQuery("SELECT .*operations_files.*bucket_key=").WithArgs("bucket", "cover.png", "cover.png").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			mock.ExpectExec("DELETE FROM .*operations_file_replaced_objects").WillReturnResult(sqlmock.NewResult(0, 1))
		}
		mock.ExpectCommit()
		if err := store.RemoveReplacedObject(t.Context(), item, func() error { t.Fatal("removed active cover"); return nil }); err != nil {
			t.Fatal(err)
		}
	}
}
