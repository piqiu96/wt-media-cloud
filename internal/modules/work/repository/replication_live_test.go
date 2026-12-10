package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/infra/database/migration"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	imagemodel "github.com/wt-media/wt-media-cloud/internal/modules/image/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/image/render"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/work/repository"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	"gorm.io/gorm"
)

func replicationStore(t *testing.T) repo.ReplicationStore {
	t.Helper()
	db := metricStore(t).DB
	if err := db.Exec("CREATE TABLE publication_batch (id BIGINT UNSIGNED PRIMARY KEY) ENGINE=InnoDB").Error; err != nil {
		t.Fatal(err)
	}
	all, err := migration.LoadDir(config.GetRuntimePaths().Migrations)
	if err != nil {
		t.Fatal(err)
	}
	origin := filepath.Base("20261208_136_work_replication")
	var selected []migration.Migration
	for _, m := range all {
		if m.Version == origin {
			selected = append(selected, m)
		}
	}
	if got, err := migration.Apply(context.Background(), db, selected); err != nil || len(got) != 1 {
		t.Fatalf("apply: %+v %v", got, err)
	}
	return repo.ReplicationStore{DB: db}
}

func TestLiveReplicationDraftAndWorkerFence(t *testing.T) {
	r := replicationStore(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	team := identity.TeamID(7)
	actor := identity.PublicUser{ID: 33, TeamID: &team, CategoryIDs: []identity.CategoryID{6}, Role: identity.RoleOperator, Status: identity.UserStatusEnabled}
	draft := model.ReplicationTask{TeamID: 7, OperatorID: 33, CategoryID: 6, Mode: "external", Platform: "bilibili", Name: "回归素材", TargetCount: 1, ComposeStrategyID: 1,
		RequestKey: "request-1", RequestHash: "hash-1", Status: model.ReplicationPending, Revision: 1, CreatedAt: now, UpdatedAt: now,
		Items: []model.ReplicationItem{{ItemOrder: 1, MediaAccountID: 87, PlatformAccountUID: "101", Status: model.ReplicationPending}}}
	saved, err := r.Create(actor, draft)
	if err != nil || saved.ID == 0 || saved.Items[0].ID == 0 {
		t.Fatalf("create: %+v %v", saved, err)
	}
	if got, err := r.Create(actor, draft); err != nil || got.ID != saved.ID {
		t.Fatalf("exact replay: %+v %v", got, err)
	}
	draft.RequestHash = "other"
	if _, err := r.Create(actor, draft); !errors.Is(err, repo.ErrReplicationConflict) {
		t.Fatalf("conflicting replay: %v", err)
	}
	outsider := actor
	outsider.ID++
	if _, err := r.Get(outsider, saved.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("another operator has access: %v", err)
	}
	changed, err := r.Change(actor, saved.ID, "start-it", "hash-2", saved.Revision, now, func(tx *gorm.DB, v model.ReplicationTask) error {
		return tx.Model(&v).Updates(map[string]any{"status": model.ReplicationMaterialPreparing, "revision": v.Revision + 1}).Error
	})
	if err != nil || changed.Status != model.ReplicationMaterialPreparing {
		t.Fatalf("start: %+v %v", changed, err)
	}
	if got, err := r.Change(actor, saved.ID, "start-it", "hash-2", saved.Revision, now, nil); err != nil || got.Revision != changed.Revision {
		t.Fatalf("command replay: %+v %v", got, err)
	}
	first, ok, err := r.Claim(context.Background(), now)
	if err != nil || !ok {
		t.Fatalf("first claim: %+v %t %v", first, ok, err)
	}
	if _, ok, err := r.Claim(context.Background(), now); err != nil || ok {
		t.Fatalf("already leased %t %v", ok, err)
	}
	next, ok, err := r.Claim(context.Background(), now.Add(6*time.Minute))
	if err != nil || !ok || *next.OperationToken == *first.OperationToken {
		t.Fatalf("lease replacement %+v %t %v", next, ok, err)
	}
	update := repo.ReplicationUpdate{TaskFields: map[string]any{"status": model.ReplicationComposing, "compose_batch_id": 42}}
	if err := r.Complete(context.Background(), first, update, now); !errors.Is(err, repo.ErrReplicationConflict) {
		t.Fatalf("superseded worker wrote: %v", err)
	}
	if err := r.Complete(context.Background(), next, update, now); err != nil {
		t.Fatal(err)
	}
	final, err := r.Get(actor, saved.ID)
	if err != nil || final.Status != model.ReplicationComposing || final.ComposeBatchID == nil || *final.ComposeBatchID != 42 {
		t.Fatalf("worker projection: %+v %v", final, err)
	}
}

func TestLiveReplicationRejectsIncompatibleCoverBeforeSaveOrStart(t *testing.T) {
	r := replicationStore(t)
	db := r.DB
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	primary := cfg.Databases[0]
	if err := db.Raw("SELECT DATABASE()").Scan(&primary.Database).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.Initialize([]config.DatabaseConfig{primary}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := db.AutoMigrate(&imagemodel.CoverTemplate{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE categories (id BIGINT PRIMARY KEY, type VARCHAR(16), name VARCHAR(60), enabled BOOLEAN,
        remark VARCHAR(60), created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO categories (id,type,name,enabled,remark) VALUES (6,?,?,TRUE,'')", identity.CategoryTypeGame, "测试游戏").Error; err != nil {
		t.Fatal(err)
	}
	makeCover := func(width, height int, key string) imagemodel.CoverTemplate {
		t.Helper()
		config, err := json.Marshal(render.DefaultDocument(width, height))
		if err != nil {
			t.Fatal(err)
		}
		cover := imagemodel.CoverTemplate{TeamID: 7, CreatedBy: 33, Name: key, RequestKey: key, Enabled: true, CategoryIDs: []string{"6"}, PlatformCodes: []string{"baidu"},
			CanvasWidth: width, CanvasHeight: height, PublishedRevision: 1, PublishedConfig: config}
		if err := db.Create(&cover).Error; err != nil {
			t.Fatal(err)
		}
		return cover
	}
	square := makeCover(1080, 1080, "square-cover")
	landscape := makeCover(1920, 1080, "landscape-cover")
	now := time.Now().UTC().Truncate(time.Microsecond)
	team := identity.TeamID(7)
	actor := identity.PublicUser{ID: 33, TeamID: &team, CategoryIDs: []identity.CategoryID{6}, Role: identity.RoleOperator, Status: identity.UserStatusEnabled}
	svc := service.ReplicationService{Repo: r}
	seed := model.ReplicationTask{TeamID: 7, OperatorID: 33, CategoryID: 6, Mode: "external", Platform: "baidu", Name: "复刻草稿", TargetCount: 1,
		ComposeStrategyID: 1, RequestKey: "legacy-draft", RequestHash: "legacy-hash", Status: model.ReplicationPending, Revision: 1, CreatedAt: now, UpdatedAt: now,
		ContentPreset: model.ReplicationPreset{CoverTemplateID: square.ID, CopywritingStyleID: "guide"},
		Items:         []model.ReplicationItem{{ItemOrder: 1, MediaAccountID: 87, PlatformAccountUID: "101", Status: model.ReplicationPending}}}
	saved, err := r.Create(actor, seed)
	if err != nil {
		t.Fatal(err)
	}
	command := service.ReplicationCommand{ExpectedRevision: saved.Revision, RequestKey: "start-legacy"}
	if _, err := svc.Command(actor, saved.ID, "start", command, now); !errors.Is(err, service.ErrReplicationCoverTemplate) {
		t.Errorf("start accepted legacy square Baidu cover: %v", err)
	}
	draft := service.ReplicationInput{Name: seed.Name, Mode: seed.Mode, Platform: seed.Platform, CategoryID: seed.CategoryID,
		SourceURL: "https://www.douyin.com/video/123", ComposeStrategyID: seed.ComposeStrategyID, TargetCount: seed.TargetCount,
		AccountIDs: []string{"87"}, ContentPreset: seed.ContentPreset, RequestKey: "create-square"}
	if _, err := svc.Create(actor, draft, now); !errors.Is(err, service.ErrReplicationCoverTemplate) {
		t.Errorf("create did not reject the cover before downstream work: %v", err)
	}
	draft.ExpectedRevision, draft.RequestKey = saved.Revision, "edit-square"
	if _, err := svc.Edit(actor, saved.ID, draft, now); !errors.Is(err, service.ErrReplicationCoverTemplate) {
		t.Errorf("edit did not reject the cover: %v", err)
	}
	current, err := r.Get(actor, saved.ID)
	if err != nil || current.Status != model.ReplicationPending || current.Revision != saved.Revision || current.Operation != "" {
		t.Fatalf("invalid request changed the draft: %+v %v", current, err)
	}
	seed.ContentPreset.CoverTemplateID, seed.RequestKey = landscape.ID, "valid-draft"
	seed.Items[0].ID = 0
	valid, err := r.Create(actor, seed)
	if err != nil {
		t.Fatal(err)
	}
	started, err := svc.Command(actor, valid.ID, "start", command, now)
	if err != nil || started.Status != model.ReplicationMaterialPreparing || started.Revision != valid.Revision+1 {
		t.Fatalf("valid landscape cover did not start: %+v %v", started, err)
	}
}
