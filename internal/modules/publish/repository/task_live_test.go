package repository_test

import (
	"context"
	"errors"
	"fmt"
	driver "github.com/go-sql-driver/mysql"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database/migration"
	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	filesrepo "github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// This creates an isolated, disposable schema, never test task rows in the live queue.
func isolated(t *testing.T) *gorm.DB {
	db := isolatedBeforeBatchExecution(t)
	applyFileMigration(t, db, "20261125_117_publication_batch_execution.sql")
	applyFileMigration(t, db, "20261125_118_publication_plan.sql")
	applyFileMigration(t, db, "20261130_127_publication_window_free_checks.sql")
	applyFileMigration(t, db, "20261208_128_publication_batch_reservation.sql")
	applyFileMigration(t, db, "20261208_132_publication_manual_claim.sql")
	applyFileMigration(t, db, "20261208_137_publication_batch_source.sql")
	return db
}

func isolatedBeforeBatchExecution(t *testing.T) *gorm.DB {
	db := isolatedDB(t, true)
	applyFileMigration(t, db, "20261209_138_publication_manual_receipt.sql")
	for _, name := range []string{"20261118_103_operations_file_delete_state.sql", "20261119_106_operations_file_deleted_at.sql", "20261119_107_publication_attempt_revision.sql", "20261120_108_publication_task_profile_reference.sql", "20261120_109_publication_attempt_admission.sql", "20261121_112_public_work.sql", "20261121_113_publication_human.sql", "20261121_114_publication_observation.sql", "20261122_115_publication_check_policy.sql", "20261125_116_publication_batch.sql", "20261127_119_work_metrics.sql", "20261128_121_publication_check_recovery.sql", "20261129_122_file_locations.sql", "20261129_123_video_library.sql", "20261129_124_publication_cover_slot.sql", "20261129_125_publication_cover_retention.sql", "20261129_126_work_platform_cover.sql", "20261208_133_work_metrics_decay.sql"} {
		applyFileMigration(t, db, name)
	}
	return db
}
func applyFileMigration(t *testing.T, db *gorm.DB, name string) {
	t.Helper()
	body, err := os.ReadFile(config.GetRuntimePaths().Migrations + "/" + name)
	if err != nil {
		t.Fatal(err)
	}
	migrations := []migration.Migration{{Version: name, Name: name, SQL: string(body)}}
	if _, err := migration.Apply(context.Background(), db, migrations); err != nil {
		t.Fatal(err)
	}
	if applied, err := migration.Apply(context.Background(), db, migrations); err != nil || len(applied) != 0 {
		t.Fatalf("migration replay: %v %v", applied, err)
	}
}
func isolatedDB(t *testing.T, fixtures bool) *gorm.DB {
	t.Helper()
	if os.Getenv("WT_MEDIA_TEST_LIVE_DB") != "1" {
		t.Skip("requires local MySQL; creates and removes an isolated test schema")
	}
	config.MustInitializeRuntimePaths()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	c := cfg.Databases[0]
	dsn := driver.NewConfig()
	dsn.User = c.Username
	dsn.Passwd = c.Password
	dsn.Net = "tcp"
	dsn.Addr = fmt.Sprintf("%s:%d", c.Host, c.Port)
	dsn.ParseTime = true
	dsn.Loc = time.UTC
	dsn.Params = map[string]string{"charset": "utf8mb4"}
	root, err := gorm.Open(gormmysql.Open(dsn.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("wt_pub_test_%d", time.Now().UnixNano())
	if err = root.Exec("CREATE DATABASE " + name + " CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci").Error; err != nil {
		t.Fatal(err)
	}
	dsn.DBName = name
	db, err := gorm.Open(gormmysql.Open(dsn.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sql, _ := db.DB()
		sql.Close()
		root.Exec("DROP DATABASE " + name)
		sql, _ = root.DB()
		sql.Close()
	})
	if !fixtures {
		return db
	}
	exec := func(q string) {
		t.Helper()
		if err := db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	// Reference ID types match current provider migrations. No foreign key checks are disabled.
	exec("CREATE TABLE media_accounts(id BIGINT UNSIGNED PRIMARY KEY)")
	exec("CREATE TABLE composite_outputs(id BIGINT UNSIGNED PRIMARY KEY, video_status VARCHAR(16) NOT NULL DEFAULT 'ready', video_checked_at DATETIME(6) NULL)")
	exec("CREATE TABLE browser_profiles(id BIGINT UNSIGNED PRIMARY KEY)")
	exec("CREATE TABLE audit_logs LIKE " + c.Database + ".audit_logs")
	body, err := os.ReadFile(config.GetRuntimePaths().Migrations + "/20261106_098_operations_files.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migration.Apply(context.Background(), db, []migration.Migration{{Version: "base_files", Name: "files", SQL: string(body)}}); err != nil {
		t.Fatal(err)
	}
	body, err = os.ReadFile(config.GetRuntimePaths().Migrations + "/20261118_102_publication_task.sql")
	if err != nil {
		t.Fatal(err)
	}
	migrations := []migration.Migration{{Version: "publication", Name: "publication", SQL: string(body)}}
	if result, err := migration.Apply(context.Background(), db, migrations); err != nil || len(result) != 1 {
		t.Fatalf("migration result=%v err=%v", result, err)
	}
	if result, err := migration.Apply(context.Background(), db, migrations); err != nil || len(result) != 0 {
		t.Fatalf("migration replay result=%v err=%v", result, err)
	}
	body, err = os.ReadFile(config.GetRuntimePaths().Migrations + "/20261118_104_publication_attempt.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migration.Apply(context.Background(), db, []migration.Migration{{Version: "attempt", Name: "attempt", SQL: string(body)}}); err != nil {
		t.Fatal(err)
	}
	body, err = os.ReadFile(config.GetRuntimePaths().Migrations + "/20261118_105_publication_resolution_note.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migration.Apply(context.Background(), db, []migration.Migration{{Version: "verification_note", Name: "verification_note", SQL: string(body)}}); err != nil {
		t.Fatal(err)
	}
	applyFileMigration(t, db, "20261208_131_publication_scheduled_publish.sql")
	exec("INSERT INTO media_accounts(id) VALUES(12)")
	exec("INSERT INTO composite_outputs(id) VALUES(42),(43),(44)")
	for id := 1; id <= 3; id++ {
		if err = db.Exec(`INSERT INTO operations_files(id,owner_id,name,extension,type,content_type,object_key,size_bytes,sha256,resource_token,uploaded_at,created_at,updated_at) VALUES(?,9,'cover','png','image','image/png',?,3,?,?,NOW(6),NOW(6),NOW(6))`, id, fmt.Sprint("cover-", id), fmt.Sprintf("%064d", id), fmt.Sprintf("%064d", id)).Error; err != nil {
			t.Fatal(err)
		}
	}
	return db
}
func task(key string, output int64, file int64) model.Task {
	now := time.Now().UTC()
	return model.Task{TeamID: 7, OperatorID: 9, CategoryID: 1, MediaAccountID: 12, CompositeOutputID: output, Platform: "baidu", PlatformAccountUID: "exact-UID", CoverFileID: file, ResourceSnapshot: []byte(`{"cover_name":"cover"}`), Content: model.Content{Description: "数据库并发测试，不会执行投稿", CoverFileID: file, PortraitCoverFileID: file, Declaration: "无需声明", Confirmed: true}, Status: "pending", Revision: 1, CreatedBy: 9, RequestKey: key, RequestHash: fmt.Sprintf("%064d", 1), CreatedAt: now, UpdatedAt: now}
}
func store(db *gorm.DB) repo.Store { return repo.Store{DB: db, LockFiles: files.LockAvailable} }
func fileStore(db *gorm.DB) filesrepo.Store {
	return filesrepo.Store{DB: db, CheckReferences: func(tx *gorm.DB, id int64) error {
		used, err := repo.FileReferenced(tx, id)
		if err != nil {
			return err
		}
		if used {
			return filesrepo.ErrInUse
		}
		return nil
	}}
}
func TestLivePublicationRejectsChangedCoverSnapshot(t *testing.T) {
	db := isolated(t)
	s := store(db)
	row := task("changed-cover", 42, 1)
	row.ResourceSnapshot = []byte(fmt.Sprintf(`{"cover_sha256":"%064d","portrait_cover_sha256":"%064d"}`, 1, 1))
	if err := db.Model(&filemodel.File{}).Where("id=?", 1).UpdateColumn("sha256", fmt.Sprintf("%064d", 2)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(row); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("accepted stale cover digest: %v", err)
	}
	row.ResourceSnapshot = []byte(fmt.Sprintf(`{"cover_sha256":"%064d","portrait_cover_sha256":"%064d"}`, 2, 2))
	if _, err := s.Create(row); err != nil {
		t.Fatalf("current cover could not be frozen: %v", err)
	}
}

func TestLivePublicationCreateRaceAndAudit(t *testing.T) {
	db := isolated(t)
	s := store(db)
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			_, err := s.Create(task(fmt.Sprint("request-", n), 42, 1))
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	success, occupied := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, repo.ErrOccupied) {
			occupied++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || occupied != 11 {
		t.Fatalf("success=%d occupied=%d", success, occupied)
	}
	var tasks, audits int64
	db.Model(&model.Task{}).Count(&tasks)
	db.Table("audit_logs").Where("target_type='publication'").Count(&audits)
	if tasks != 1 || audits != 1 {
		t.Fatalf("tasks=%d audits=%d", tasks, audits)
	}
	var v model.Task
	db.First(&v)
	again, err := s.Create(v)
	if err != nil || again.ID != v.ID {
		t.Fatalf("idempotent retry: %v %+v", err, again)
	}
	v.RequestHash = fmt.Sprintf("%064d", 2)
	if _, err := s.Create(v); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("same key changed content: %v", err)
	}
	if err := fileStore(db).BeginDelete(1); !errors.Is(err, filesrepo.ErrInUse) {
		t.Fatalf("referenced file deletable: %v", err)
	}
}
func TestLiveReferenceCreationAndDeleteSerialize(t *testing.T) {
	db := isolated(t)
	locked, release := make(chan struct{}), make(chan struct{})
	s := store(db)
	s.LockFiles = func(tx *gorm.DB, ids []int64) error {
		if err := files.LockAvailable(tx, ids); err != nil {
			return err
		}
		close(locked)
		<-release
		return nil
	}
	created, deleted := make(chan error, 1), make(chan error, 1)
	go func() { _, err := s.Create(task("racing-reference", 43, 2)); created <- err }()
	<-locked
	go func() { deleted <- fileStore(db).BeginDelete(2) }()
	close(release)
	if err := <-created; err != nil {
		t.Fatal(err)
	}
	if err := <-deleted; !errors.Is(err, filesrepo.ErrInUse) {
		t.Fatalf("delete won against saved reference: %v", err)
	}
	if err := fileStore(db).BeginDelete(3); err != nil {
		t.Fatal(err)
	}
	if _, err := store(db).Create(task("delete-first", 44, 3)); !errors.Is(err, files.ErrNotFound) {
		t.Fatalf("reference created after deleting marker: %v", err)
	}
	var before filemodel.File
	if err := db.First(&before, 3).Error; err != nil {
		t.Fatal(err)
	}
	if before.DeletedAt == nil {
		t.Fatal("deletion time not recorded")
	}
	if err := fileStore(db).BeginDelete(3); err != nil {
		t.Fatalf("deletion retry: %v", err)
	}
	var after filemodel.File
	if err := db.First(&after, 3).Error; err != nil {
		t.Fatal(err)
	}
	if after.DeletedAt == nil || !before.DeletedAt.Equal(*after.DeletedAt) {
		t.Fatal("retry changed deletion time")
	}
	if err := fileStore(db).Delete(3); err != nil {
		t.Fatal(err)
	}
}
func TestLiveEditRevisionAndAuditRollback(t *testing.T) {
	db := isolated(t)
	s := store(db)
	v, err := s.Create(task("edit", 42, 1))
	if err != nil {
		t.Fatal(err)
	}
	v.AuditActor = 10
	v.Content.Description = "新文案"
	edited, err := s.Edit(v, 1)
	if err != nil || edited.Revision != 2 || edited.CreatedBy != 9 {
		t.Fatalf("edit=%+v err=%v", edited, err)
	}
	if _, err = s.Edit(v, 1); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("stale edit=%v", err)
	}
	if err = db.Exec("DROP TABLE audit_logs").Error; err != nil {
		t.Fatal(err)
	}
	edited.Content.Description = "must rollback"
	if _, err = s.Edit(edited, 2); err == nil {
		t.Fatal("audit error ignored")
	}
	got, err := s.Get(v.ID)
	if err != nil || got.Revision != 2 || got.Content.Description != "新文案" {
		t.Fatalf("audit failure overwrote task=%+v err=%v", got, err)
	}
}

// URL inputs do not create file_id references. Only saved publication covers block deletion.
func TestLiveURLOnlyProductionInputDoesNotBlockDeletion(t *testing.T) {
	db := isolated(t)
	if err := db.Exec("CREATE TABLE compose_strategies(id BIGINT PRIMARY KEY, config_json JSON)").Error; err != nil {
		t.Fatal(err)
	}
	raw := fmt.Sprintf(`{"intro_video_url":"http://localhost/api/v1/file-resources/%064d","external":"https://example.com/intro.mp4"}`, 1)
	if err := db.Exec("INSERT INTO compose_strategies VALUES(1,?)", raw).Error; err != nil {
		t.Fatal(err)
	}
	if err := fileStore(db).BeginDelete(1); err != nil {
		t.Fatal(err)
	}
	if err := fileStore(db).Delete(1); err != nil {
		t.Fatal(err)
	}
	if _, err := (filesrepo.Store{DB: db}).Find(1); !errors.Is(err, files.ErrNotFound) {
		t.Fatalf("URL-only file deletion: %v", err)
	}
}

func TestLiveFullMigrationChain(t *testing.T) {
	db := isolatedDB(t, false)
	all, err := migration.LoadDir(config.GetRuntimePaths().Migrations)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := migration.Apply(context.Background(), db, all)
	if err != nil || len(applied) != len(all) {
		t.Fatalf("fresh migration chain applied=%d/%d err=%v", len(applied), len(all), err)
	}
	replay, err := migration.Apply(context.Background(), db, all)
	if err != nil || len(replay) != 0 {
		t.Fatalf("migration replay applied=%d err=%v", len(replay), err)
	}
	t.Logf("fresh schema and replay: %d migrations", len(all))
}
func TestLiveTaskListFiltersScopeAndRealSummary(t *testing.T) {
	db := isolated(t)
	s := store(db)
	for i := int64(0); i < 3; i++ {
		v := task(fmt.Sprint("list-", i), 42+i, 1)
		if i == 1 {
			v.OperatorID = 10
		}
		if i == 2 {
			v.OperatorID = 10
			v.TeamID = 8
		}
		if _, err := s.Create(v); err != nil {
			t.Fatal(err)
		}
	}
	team := identity.TeamID(7)
	actor := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	f := repo.Filter{Actor: actor, Page: 1, PageSize: 1}
	items, total, err := s.List(f)
	if err != nil || total != 1 || len(items) != 1 || items[0].OperatorID != 9 || items[0].TeamID != 7 {
		t.Fatalf("operator scope %v %d %v", items, total, err)
	}
	f.Actor.Role = identity.RoleSeniorOperator
	items, total, err = s.List(f)
	if err != nil || total != 2 || len(items) != 1 {
		t.Fatalf("senior pagination total=%d items=%d err=%v", total, len(items), err)
	}
	f.Status = "running"
	counts, err := s.Summary(f)
	if err != nil || counts["all"] != 2 || counts["running"] != 0 {
		t.Fatalf("summary used page/status or leaked team: %v %v", counts, err)
	}
	f.Platform = "bilibili"
	_, total, err = s.List(f)
	if err != nil || total != 0 {
		t.Fatalf("platform filter total=%d err=%v", total, err)
	}
	f.Platform = ""
	f.Status = ""
	f.CategoryID = 2
	_, total, err = s.List(f)
	if err != nil || total != 0 {
		t.Fatalf("category filter total=%d err=%v", total, err)
	}
	f.CategoryID = 0
	future := time.Now().UTC().Add(time.Hour)
	f.CreatedFrom = &future
	_, total, err = s.List(f)
	if err != nil || total != 0 {
		t.Fatalf("date filter total=%d err=%v", total, err)
	}
}

// A fresh upload has no deletion time and can be referenced immediately.
func TestLiveUploadedFileHasNoDeletionTimeAndCanBeReferenced(t *testing.T) {
	db := isolated(t)
	now := time.Now().UTC()
	f := filemodel.File{OwnerID: 9, Name: "new-upload", Extension: "png", Type: "image", ContentType: "image/png", ObjectKey: "fresh-upload", SizeBytes: 3, SHA256: fmt.Sprintf("%064d", 8), ResourceToken: fmt.Sprintf("%064d", 8), UploadedAt: &now, CreatedAt: now, UpdatedAt: now}
	if err := (filesrepo.Store{DB: db}).Insert(&f); err != nil {
		t.Fatal(err)
	}
	var saved filemodel.File
	if err := db.First(&saved, f.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.DeletedAt != nil {
		t.Fatalf("new upload persisted deleted_at=%v", saved.DeletedAt)
	}
	if _, err := store(db).Create(task("fresh-upload", 42, f.ID)); err != nil {
		t.Fatalf("reference fresh upload: %v", err)
	}
	if err := fileStore(db).BeginDelete(f.ID); !errors.Is(err, files.ErrInUse) {
		t.Fatalf("referenced fresh upload deletion: %v", err)
	}
}

func TestLiveFileDeletionMigrationPreservesPendingDeletion(t *testing.T) {
	db := isolatedDB(t, true)
	if err := db.Exec("UPDATE operations_files SET delete_state='' WHERE id=1").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE operations_files SET delete_state='deleting' WHERE id=2").Error; err != nil {
		t.Fatal(err)
	}
	sql, err := os.ReadFile(config.GetRuntimePaths().Migrations + "/20261118_103_operations_file_delete_state.sql")
	if err != nil {
		t.Fatal(err)
	}
	migrations := []migration.Migration{{Version: "file_state_repair", Name: "file_state_repair", SQL: string(sql)}}
	if applied, err := migration.Apply(context.Background(), db, migrations); err != nil || len(applied) != 1 {
		t.Fatalf("repair applied=%v err=%v", applied, err)
	}
	for id, want := range map[int64]string{1: "ready", 2: "deleting", 3: "ready"} {
		var state string
		if err := db.Raw("SELECT delete_state FROM operations_files WHERE id=?", id).Scan(&state).Error; err != nil {
			t.Fatal(err)
		}
		if state != want {
			t.Fatalf("file %d state=%s want=%s", id, state, want)
		}
	}
	if applied, err := migration.Apply(context.Background(), db, migrations); err != nil || len(applied) != 0 {
		t.Fatalf("repair replay=%v err=%v", applied, err)
	}
	if err := db.Exec("UPDATE operations_files SET delete_state='' WHERE id=3").Error; err == nil {
		t.Fatal("empty state accepted after repair")
	}
	applyFileMigration(t, db, "20261119_106_operations_file_deleted_at.sql")
	for id := int64(1); id <= 3; id++ {
		var f filemodel.File
		if err := db.First(&f, id).Error; err != nil {
			t.Fatal(err)
		}
		if (f.DeletedAt != nil) != (id == 2) {
			t.Fatalf("file %d deleted_at=%v", id, f.DeletedAt)
		}
	}
	for _, name := range []string{"20261129_122_file_locations.sql", "20261129_123_video_library.sql", "20261129_124_publication_cover_slot.sql", "20261129_125_publication_cover_retention.sql"} {
		applyFileMigration(t, db, name)
	}
	if err := fileStore(db).BeginDelete(2); err != nil {
		t.Fatal(err)
	}
	if err := fileStore(db).Delete(2); err != nil {
		t.Fatal(err)
	}

}

func TestLivePortraitCoverIsProtectedAndListed(t *testing.T) {
	db := isolated(t)
	v := task("portrait-reference", 42, 1)
	v.Content.PortraitCoverFileID = 2
	v, err := store(db).Create(v)
	if err != nil {
		t.Fatal(err)
	}
	if err = fileStore(db).BeginDelete(2); !errors.Is(err, files.ErrInUse) {
		t.Fatalf("portrait deletion: %v", err)
	}
	refs, err := repo.ListFileReference(db, identity.PublicUser{ID: 9, Role: identity.RoleAdmin, Status: identity.UserStatusEnabled}, 2)
	if err != nil || len(refs) != 1 || refs[0].ID != fmt.Sprint(v.ID) {
		t.Fatalf("portrait reference: %+v %v", refs, err)
	}
}

func seedEditableCover(t *testing.T, db *gorm.DB, id int64, slot string) {
	t.Helper()
	if err := db.Exec(`UPDATE operations_files SET bucket_key='wt-media', object_key=?, publication_cover_slot=?, metadata_json=? WHERE id=?`,
		fmt.Sprintf("file-ku/files/generated/publication/%d/image.png", id), fmt.Sprintf("%064d", id),
		fmt.Sprintf(`{"origin_type":"publication_template","origin_note":%q}`, slot), id).Error; err != nil {
		t.Fatal(err)
	}
}

func editableCoverStore(t *testing.T) (*gorm.DB, repo.Store) {
	t.Helper()
	db := isolated(t)
	if err := db.Exec("ALTER TABLE operations_files ADD COLUMN metadata_json JSON NULL").Error; err != nil {
		t.Fatal(err)
	}
	s := store(db)
	s.ReplaceCover = filesrepo.ReplaceSavedPublicationCover
	seedEditableCover(t, db, 1, "百度横版 16:9")
	seedEditableCover(t, db, 2, "百度横版 16:9")
	return db, s
}

func createEditableCoverTask(t *testing.T, s repo.Store) model.Task {
	t.Helper()
	row := task("edit-cover-in-place", 42, 1)
	row.Content.PortraitCoverFileID = 3
	row, err := s.Create(row)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func taskWithEditedCover(row model.Task) model.Task {
	row.AuditActor = 9
	row.CoverFileID, row.Content.CoverFileID = 2, 2
	row.ResourceSnapshot = []byte(fmt.Sprintf(`{"cover_sha256":"%064d"}`, 2))
	return row
}

func TestLiveEditKeepsDedicatedCoverID(t *testing.T) {
	db, s := editableCoverStore(t)
	row := createEditableCoverTask(t, s)
	edit := taskWithEditedCover(row)
	updated, err := s.Edit(edit, row.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if updated.CoverFileID != row.CoverFileID || updated.Content.CoverFileID != row.CoverFileID {
		t.Fatalf("saved cover ID changed from %d to %d", row.CoverFileID, updated.CoverFileID)
	}
	file, err := fileStore(db).Find(row.CoverFileID)
	if err != nil || file.SHA256 != fmt.Sprintf("%064d", 2) {
		t.Fatalf("original ID does not read replacement bytes: %v %v", file.SHA256, err)
	}
}

func TestLiveEditRollsBackCoverPromotion(t *testing.T) {
	db, s := editableCoverStore(t)
	row := createEditableCoverTask(t, s)
	failure := errors.New("save interrupted after cover replacement")
	s.ReplaceCover = func(tx *gorm.DB, current, next filemodel.File) (filemodel.File, error) {
		if _, err := filesrepo.ReplaceSavedPublicationCover(tx, current, next); err != nil {
			return filemodel.File{}, err
		}
		return filemodel.File{}, failure
	}
	edit := taskWithEditedCover(row)
	if _, err := s.Edit(edit, row.Revision); !errors.Is(err, failure) {
		t.Fatalf("expected rollback, got %v", err)
	}
	for _, id := range []int64{1, 2} {
		file, err := fileStore(db).Find(id)
		if err != nil || file.SHA256 != fmt.Sprintf("%064d", id) {
			t.Fatalf("file %d after rollback: %s %v", id, file.SHA256, err)
		}
	}
	var queued int64
	if err := db.Model(&filesrepo.ReplacedObject{}).Count(&queued).Error; err != nil || queued != 0 {
		t.Fatalf("rolled-back objects queued for removal: %d %v", queued, err)
	}
	if err := db.Model(&model.Task{}).Where("id=?", row.ID).Updates(map[string]any{"revision": row.Revision + 1, "authorized_at": time.Now().UTC()}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Edit(edit, row.Revision); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("stale edit changed an authorized task: %v", err)
	}
}

func TestLiveEditNeverReplacesSharedCover(t *testing.T) {
	db, s := editableCoverStore(t)
	row := createEditableCoverTask(t, s)
	other := task("other-cover-user", 43, 1)
	if _, err := s.Create(other); err != nil {
		t.Fatal(err)
	}
	updated, err := s.Edit(taskWithEditedCover(row), row.Revision)
	if err != nil || updated.CoverFileID != 2 {
		t.Fatalf("shared file should remain separate: %d %v", updated.CoverFileID, err)
	}
	original, err := fileStore(db).Find(1)
	if err != nil || original.SHA256 != fmt.Sprintf("%064d", 1) {
		t.Fatalf("other task lost the original: %s %v", original.SHA256, err)
	}
}

func TestLiveEditBatchKeepsDedicatedCoverID(t *testing.T) {
	db, s := editableCoverStore(t)
	content := task("unused", 42, 1).Content
	content.PortraitCoverFileID = 3
	batch, err := s.CreateBatch(model.Batch{TeamID: 7, OperatorID: 9, CreatedBy: 9, Name: "batch", Platform: "baidu", Revision: 1,
		RequestKey: "cover-batch", RequestHash: "cover-batch", ConfigurationStatus: model.BatchReady, ExecutionStatus: model.BatchNotStarted,
		Targets:          []model.BatchTarget{{CategoryID: 1, TargetCount: 1}},
		Config:           model.BatchConfig{Candidates: []model.BatchCandidate{{RowKey: "one", BatchPair: model.BatchPair{CategoryID: 1, MediaAccountID: 12, CompositeOutputID: 42}, Content: content}}},
		ExecutionSetting: model.BatchExecutionSetting{ConcurrencyLimit: 1, ExceptionTaskLimit: 1, BetweenGroupPolicy: "auto_continue"},
	})
	if err != nil {
		t.Fatal(err)
	}
	batch.Config.Candidates[0].Content.CoverFileID = 2
	batch.Readiness.CoverResources = []model.BatchCoverResource{{RowKey: "one", CoverDigests: [3]string{fmt.Sprintf("%064d", 3)}}}
	if _, err := s.EditBatch(batch, batch.Revision); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("batch accepted stale image: %v", err)
	}
	batch.Readiness.CoverResources[0].CoverDigests[0] = fmt.Sprintf("%064d", 2)
	updated, err := s.EditBatch(batch, batch.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if id := updated.Config.Candidates[0].Content.CoverFileID; id != 1 {
		t.Fatalf("batch cover ID changed: %d", id)
	}
	file, err := fileStore(db).Find(1)
	if err != nil || file.SHA256 != fmt.Sprintf("%064d", 2) {
		t.Fatalf("batch cover digest: %s %v", file.SHA256, err)
	}
	if _, err := fileStore(db).Find(2); !errors.Is(err, filesrepo.ErrNotFound) {
		t.Fatalf("temp record retained after save: %v", err)
	}
	if path := updated.Readiness.CoverResources[0].CoverResourcePath; !strings.HasPrefix(path, "/api/v1/file-access/1/") {
		t.Fatalf("batch projected temporary access path: %s", path)
	}
}
