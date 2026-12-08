package repository_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database/migration"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/work/repository"
	"gorm.io/gorm"
)

func TestLiveReplicationDraftAndWorkerFence(t *testing.T) {
	metric := metricStore(t)
	db := metric.DB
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
	r := repo.ReplicationStore{DB: db}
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
