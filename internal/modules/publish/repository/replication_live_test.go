package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	filerepo "github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	accounts "github.com/wt-media/wt-media-cloud/internal/modules/mediaaccount/service"
	outputmodel "github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	production "github.com/wt-media/wt-media-cloud/internal/modules/production/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	service "github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
	workmodel "github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	workrepo "github.com/wt-media/wt-media-cloud/internal/modules/work/repository"
	workservice "github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	"gorm.io/gorm"
)

func TestReplicationBatchLiveReservationRaceAndStart(t *testing.T) {
	ctx := context.Background()
	db := isolated(t)
	applyFileMigration(t, db, "20261208_136_work_replication.sql")
	applyFileMigration(t, db, "20261208_137_publication_batch_source.sql")
	if err := db.Exec("INSERT INTO browser_profiles(id) VALUES(37)").Error; err != nil {
		t.Fatal(err)
	}
	s := store(db)
	row := model.BatchCandidate{BatchPair: model.BatchPair{CategoryID: 1, MediaAccountID: 12, CompositeOutputID: 42},
		RowKey: "42", InputRevision: "1", FieldRevisions: map[string]string{}, Content: task("ignored", 42, 1).Content}
	row.Content.PortraitCoverFileID = 2
	input := model.Batch{TeamID: 7, OperatorID: 9, CreatedBy: 9, Name: "复刻", Platform: "baidu",
		Revision: 1, RequestKey: "replication-prepare", RequestHash: "replication-hash", ConfigurationStatus: model.BatchReady,
		ExecutionStatus: model.BatchNotStarted, Targets: []model.BatchTarget{{CategoryID: 1, TargetCount: 1}},
		Config:              model.BatchConfig{Candidates: []model.BatchCandidate{row}},
		ReplicationAccounts: map[string]string{"12": "fixture-uid"},
		ExecutionSetting:    model.BatchExecutionSetting{ConcurrencyLimit: 1, ExceptionTaskLimit: 1, BetweenGroupPolicy: "pause_on_exception"},
	}
	manual := input
	manual.RequestKey, manual.RequestHash = "legacy", "legacy"
	manual.Config = model.BatchConfig{Candidates: []model.BatchCandidate{}}
	old, err := s.CreateBatch(manual)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.ReplicationBatchFacts(ctx, old.ID); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("ordinary batch read as replication: %v", err)
	}

	type result struct {
		batch model.Batch
		err   error
	}
	out := make(chan result, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			batch, err := s.CreateReplicationBatch(ctx, input)
			out <- result{batch, err}
		}()
	}
	wg.Wait()
	close(out)
	var batchID uint64
	for actual := range out {
		if actual.err != nil || actual.batch.ID == 0 || batchID != 0 && batchID != actual.batch.ID {
			t.Fatalf("concurrent same-key preparation: id %d, prior %d, err %v", actual.batch.ID, batchID, actual.err)
		}
		batchID = actual.batch.ID
	}
	different := input
	different.RequestKey = "other-request"
	if _, err := s.CreateReplicationBatch(ctx, different); !errors.Is(err, repo.ErrOccupied) {
		t.Fatalf("different request can reserve the same output: %v", err)
	}
	var count int64
	if err := db.Table("publication_batch").Where("source_type=?", "replication").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("replication batch count %d, %v", count, err)
	}
	occupied, err := s.OutputOccupancies("baidu", []int64{42})
	if err != nil || len(occupied) != 1 || occupied[0].BatchID != batchID || occupied[0].Hard {
		t.Fatalf("soft reservation = %+v, %v", occupied, err)
	}

	team := identity.TeamID(7)
	a := identity.PublicUser{ID: 9, TeamID: &team, CategoryIDs: []identity.CategoryID{1}, Role: identity.RoleOperator, Status: identity.UserStatusEnabled}
	exec := repo.ExecutionStore{Store: s, ReadInput: func(_ *gorm.DB, task model.Task) (model.ExecutionInput, error) {
		return model.ExecutionInput{PlatformUID: task.PlatformAccountUID, Content: task.Content}, nil
	}}
	svc := service.Service{BatchRepo: s, BatchExecutionRepo: exec, Repo: s,
		Account: func(_ identity.PublicUser, key string) (accounts.Account, error) {
			return accounts.Account{ID: key, UserID: a.ID, TeamID: &team, CategoryIDs: a.CategoryIDs, Platform: "baidu", Enabled: true,
				IdentificationStatus: accounts.IdentificationIdentified, PlatformLoginStatus: accounts.PlatformLoginNormal,
				PlatformAccountID: "fixture-uid", BrowserProfileID: "37"}, nil
		},
		Output: func(_ identity.PublicUser, id int64) (production.ComposeOutputDetail, error) {
			return production.ComposeOutputDetail{Output: outputmodel.CompositeOutput{ID: id, TeamID: 7, CategoryID: 1,
				Platforms: []string{"baidu"}, Video: outputmodel.ComposeOutputVideo{Status: "ready"}, FileSizeBytes: 3, SHA256: strings.Repeat("a", 64)}}, nil
		},
		File: func(_ context.Context, _ identity.PublicUser, id, _ int64) (filemodel.File, error) {
			slot := "baidu-landscape"
			if id == 2 {
				slot = "baidu-portrait"
			}
			spec, ok := files.PublicationCoverSlot(slot)
			if !ok {
				t.Fatalf("missing publication cover slot %q", slot)
			}
			meta, err := json.Marshal(filemodel.ImageMetadata{Width: spec.MinWidth, Height: spec.MinHeight, Format: "png"})
			return filemodel.File{ID: id, Type: "image", SizeBytes: 3, SHA256: strings.Repeat("b", 64), MetadataJSON: meta}, err
		},
	}
	ready, err := svc.ReadReplicationBatch(ctx, a, batchID)
	if err != nil || ready.Started || ready.ExecutionStatus != model.BatchNotStarted || len(ready.Items) != 1 || ready.Items[0].PublicationTaskID != 0 {
		t.Fatalf("ready facts = %+v, %v", ready, err)
	}
	work := workrepo.ReplicationStore{DB: db}
	now := time.Now().UTC().Truncate(time.Microsecond)
	outputID := int64(42)
	control, err := work.Create(a, workmodel.ReplicationTask{TeamID: 7, OperatorID: 9, CategoryID: 1, Name: "复刻控制单", Mode: "external", Platform: "baidu", ComposeStrategyID: 1,
		Status: workmodel.ReplicationComposing, TargetCount: 2, ComposedCount: 1, Revision: 1, RequestKey: "work-create", RequestHash: "work-create-hash", CreatedAt: now, UpdatedAt: now,
		Items: []workmodel.ReplicationItem{{ItemOrder: 1, MediaAccountID: 12, CompositeOutputID: &outputID, Status: "composed"}, {ItemOrder: 2, MediaAccountID: 13, Status: "compose_failed"}}})
	if err != nil {
		t.Fatal(err)
	}
	claimed, found, err := work.Claim(ctx, now)
	if err != nil || !found || claimed.ID != control.ID {
		t.Fatalf("composition claim: %+v, %v", claimed, err)
	}
	candidate := `{"basis_hash":"fixture","row":{}}`
	item := claimed.Items[0]
	item.PreparedCandidate, item.CandidateFileIDs = &candidate, []int64{1, 2}
	if err = work.Complete(ctx, claimed, workrepo.ReplicationUpdate{TaskFields: map[string]any{"status": workmodel.ReplicationComposePartial}, Items: []workmodel.ReplicationItem{item}}, now); err != nil {
		t.Fatal(err)
	}
	file := filerepo.Store{DB: db, CheckReferences: workservice.CheckReplicationFileReferences}
	if err = file.BeginDelete(1); !errors.Is(err, filerepo.ErrInUse) {
		t.Fatalf("cached cover lacked its own reference: %v", err)
	}
	loaded, err := work.Get(a, control.ID)
	if err != nil || loaded.Items[0].PreparedCandidate == nil {
		t.Fatalf("candidate not durable: %+v, %v", loaded, err)
	}
	workAPI := workservice.ReplicationService{Repo: work}
	if _, err = workAPI.Command(a, control.ID, "degrade-to-publish", workservice.ReplicationCommand{ExpectedRevision: loaded.Revision, RequestKey: "work-degrade"}, now); err != nil {
		t.Fatal(err)
	}
	claimed, found, err = work.Claim(ctx, now)
	if err != nil || !found || claimed.TargetCount != 2 || !claimed.Degraded || claimed.Items[0].PreparedCandidate == nil {
		t.Fatalf("degraded claim lost original target or prepared row: %+v, %v", claimed, err)
	}
	items := slices.Clone(claimed.Items)
	items[0].PreparedCandidate, items[0].Status, items[1].Status = nil, "publish_ready", "dropped"
	items[0].CoverFileID = &ready.Items[0].CoverFileID
	if err = work.Complete(ctx, claimed, workrepo.ReplicationUpdate{TaskFields: map[string]any{"status": workmodel.ReplicationPublishReady, "publication_batch_id": batchID, "publication_batch_revision": ready.Revision, "operation": ""}, Items: items}, now); err != nil {
		t.Fatal(err)
	}
	if used, err := workrepo.ReplicationFileReferenced(db, 1); err != nil || used {
		t.Fatalf("linked batch left a redundant replication reference: %t, %v", used, err)
	}
	if used, err := repo.FileReferenced(db, 1); err != nil || !used {
		t.Fatalf("linked batch lost its cover reference: %t, %v", used, err)
	}
	readyControl, err := work.Get(a, control.ID)
	if err != nil || readyControl.PublicationBatchID == nil || *readyControl.PublicationBatchID != batchID || readyControl.TargetCount != 2 {
		t.Fatalf("publication association: %+v %v", readyControl, err)
	}
	if err := db.Model(&filemodel.File{}).Where("id=?", *items[0].CoverFileID).UpdateColumns(map[string]any{
		"bucket_key": "fixture", "object_key": filemodel.GeneratedPrefix + "replication-cover.png",
	}).Error; err != nil {
		t.Fatal(err)
	}
	preview, err := workAPI.Get(a, control.ID)
	if err != nil || preview.Items[0].CoverURL == "" || preview.Items[0].CoverVersion == "" || readyControl.Items[0].CoverURL != "" {
		t.Fatalf("cover access path was not populated at authorized read: %+v %v", preview, err)
	}
	if err = db.Model(&filemodel.File{}).Where("id=?", *items[0].CoverFileID).UpdateColumns(map[string]any{
		"sha256":     strings.Repeat("f", 64),
		"object_key": filemodel.GeneratedPrefix + "replication-cover-v2.png",
	}).Error; err != nil {
		t.Fatal(err)
	}
	fresh, err := workAPI.Get(a, control.ID)
	if err != nil || fresh.Items[0].CoverVersion == preview.Items[0].CoverVersion {
		t.Fatalf("in-place cover replacement left stale display attributes: %+v %v", fresh, err)
	}
	linked, err := s.GetBatch(batchID)
	if err != nil || linked.SourceType != model.BatchSourceReplication {
		t.Fatalf("missing batch source: %+v %v", linked, err)
	}
	linked.Config.Candidates[0].CompositeOutputID = 43
	if _, err := s.EditBatch(linked, linked.Revision); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("linked batch changed its output: %v", err)
	}
	observing, found, err := work.Claim(ctx, now)
	if err != nil || !found {
		t.Fatalf("ready observation claim: %+v %v", observing, err)
	}
	if _, err = workAPI.Command(a, control.ID, "publish", workservice.ReplicationCommand{ExpectedRevision: readyControl.Revision, RequestKey: "work-publish"}, now); err != nil {
		t.Fatalf("read-only lease prevented publish command: %v", err)
	}
	if err := work.Complete(ctx, observing, workrepo.ReplicationUpdate{}, now); !errors.Is(err, workrepo.ErrReplicationConflict) {
		t.Fatalf("superseded observation updated the command: %v", err)
	}
	other := a
	other.ID++
	if _, err := svc.StartReplicationBatch(ctx, other, batchID, ready.Revision, "replication-start"); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("foreign operator can start replication: %v", err)
	}
	startPreview, err := svc.PreviewBatchExecution(ctx, a, batchID, service.BatchPreviewInput{
		ExpectedRevision: ready.Revision, RowKeys: []string{row.RowKey},
	})
	if err != nil || !startPreview.CanStart {
		t.Fatalf("original account and covers must pass execution preview: %+v, %v", startPreview, err)
	}
	account := svc.Account
	svc.Account = func(actor identity.PublicUser, key string) (accounts.Account, error) {
		v, err := account(actor, key)
		v.PlatformAccountID = "rebound-uid"
		return v, err
	}
	_, err = svc.StartReplicationBatch(ctx, a, batchID, ready.Revision, "replication-start")
	var conflict *repo.BatchExecutionConflict
	if !errors.As(err, &conflict) || len(conflict.Issues) != 1 || conflict.Issues[0].RowKey != row.RowKey || conflict.Issues[0].Code != "execution_input_unavailable" {
		t.Fatalf("rebound account must fail execution input validation for the replication row: %#v", err)
	}
	svc.Account = account
	edited, err := s.GetBatch(batchID)
	if err != nil {
		t.Fatal(err)
	}
	edited.Config.Candidates[0].Content.Description = "已更新封面说明"
	edited, err = s.EditBatch(edited, edited.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.StartReplicationBatch(ctx, a, batchID, ready.Revision, "replication-start"); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("stale preview authorized revised content: %v", err)
	}
	started, err := svc.StartReplicationBatch(ctx, a, batchID, edited.Revision, "replication-start")
	if err != nil || started.CreatedCount != 1 || started.Revision != edited.Revision+1 {
		t.Fatalf("start = %+v, %v", started, err)
	}
	current, err := svc.ReadReplicationBatch(ctx, a, batchID)
	if err != nil || !current.Started || current.Items[0].PublicationTaskID == 0 || current.UnresolvedCount != 1 || current.PublishedCount != 0 {
		t.Fatalf("running facts = %+v, %v", current, err)
	}
	publication := current.Items[0].PublicationTaskID
	if err := db.Model(&model.Task{}).Where("id=?", publication).UpdateColumns(map[string]any{"status": model.StatusScheduled, "scheduled_publish_at": now.Add(time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	if scheduled, err := svc.ReadReplicationBatch(ctx, a, batchID); err != nil || scheduled.PublishedCount != 0 || scheduled.UnresolvedCount != 1 {
		t.Fatalf("scheduled receipt counted as public: %+v %v", scheduled, err)
	}
	if err := db.Model(&model.Task{}).Where("id=?", publication).UpdateColumn("status", model.StatusPublished).Error; err != nil {
		t.Fatal(err)
	}
	if unlinked, err := svc.ReadReplicationBatch(ctx, a, batchID); err != nil || unlinked.PublishedCount != 0 || unlinked.UnresolvedCount != 1 || !unlinked.HasException {
		t.Fatalf("unlinked task counted as public: %+v %v", unlinked, err)
	}
	svc.Account = nil
	replay, err := svc.StartReplicationBatch(ctx, a, batchID, edited.Revision, "replication-start")
	if err != nil || !reflect.DeepEqual(replay, started) {
		t.Fatalf("start receipt replay = %+v, %v", replay, err)
	}
	if _, err := svc.StartReplicationBatch(ctx, a, batchID, edited.Revision, "different-start"); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("different start key = %v", err)
	}
	occupied, err = s.OutputOccupancies("baidu", []int64{42})
	if err != nil || len(occupied) != 1 || !occupied[0].Hard {
		t.Fatalf("hard occupation = %+v, %v", occupied, err)
	}
}
