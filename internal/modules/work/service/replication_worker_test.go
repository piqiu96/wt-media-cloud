package service

import (
	"context"
	"errors"
	"reflect"
	"testing"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	composemodel "github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	production "github.com/wt-media/wt-media-cloud/internal/modules/production/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
)

func TestReplicationKeepsStableAccountToComposeMapping(t *testing.T) {
	first, second, output := int64(30), int64(31), int64(99)
	task := model.ReplicationTask{TargetCount: 2, Status: model.ReplicationComposing, Items: []model.ReplicationItem{{ID: 1, MediaAccountID: 8, ComposeTaskID: &first}, {ID: 2, MediaAccountID: 9, ComposeTaskID: &second}}}
	facts := production.ReplicationComposition{Items: []production.ReplicationComposeItem{{TaskID: second, Status: composemodel.ComposeTaskSuccess, OutputID: &output}, {TaskID: first, Status: composemodel.ComposeTaskFailed, ErrorMessage: "合成失败"}}}
	projected, err := projectReplicationComposition(task, facts, false)
	if err != nil || len(projected.Items) != 2 || projected.Items[0].Status != "compose_failed" || projected.Items[1].MediaAccountID != 9 || projected.Items[1].CompositeOutputID == nil || *projected.Items[1].CompositeOutputID != 99 {
		t.Fatalf("composition mapped by position after dispatch: %+v %v", projected, err)
	}
	if projected.TaskFields["composed_count"] != uint(1) || projected.TaskFields["status"] != model.ReplicationComposePartial {
		t.Fatalf("incorrect partial result: %+v", projected.TaskFields)
	}
	if task.Items[0].Status != "" || task.TargetCount != 2 {
		t.Fatalf("task mutated in flight: %+v", task)
	}
}

func TestReplicationWaitsForPublicationAndKeepsTargetAfterDegrade(t *testing.T) {
	task := model.ReplicationTask{TargetCount: 3, Status: model.ReplicationPublishing}
	for _, tc := range []struct {
		ended              bool
		pending, published int64
		want               string
	}{
		{false, 0, 2, ""}, {true, 1, 2, ""}, {true, 0, 2, model.ReplicationPartialCompleted}, {true, 0, 0, model.ReplicationFailed},
	} {
		projected := projectReplicationPublication(task, ReplicationPublication{Ended: tc.ended, UnresolvedCount: tc.pending, PublishedCount: tc.published})
		actual, _ := projected.TaskFields["status"].(string)
		if actual != tc.want {
			t.Fatalf("unexpected terminal projection: %+v", projected.TaskFields)
		}
		if _, ok := projected.TaskFields["target_count"]; ok {
			t.Fatal("original target reset")
		}
	}
}

func TestReplicationPreparationRetainsSuccessfulRowsForRetryAndDegrade(t *testing.T) {
	first, second := int64(61), int64(62)
	task := model.ReplicationTask{TargetCount: 2, Status: model.ReplicationComposing, Items: []model.ReplicationItem{
		{ID: 1, MediaAccountID: 4, CompositeOutputID: &first, Status: "composed"},
		{ID: 2, MediaAccountID: 5, CompositeOutputID: &second, Status: "composed"},
	}}
	publisher := &replicationPrepareFixture{result: ReplicationPublication{PreparationFailures: map[int64]string{second: "封面失败"},
		Prepared: map[int64]ReplicationPrepared{first: {Candidate: `{"row":"first"}`, FileIDs: []int64{12}}}}, err: ErrReplicationContent}
	out, err := prepareReplicationPublication(context.Background(), identity.PublicUser{}, task, publisher)
	if err != nil || len(out.Items) != 2 || out.Items[0].Status != "composed" || out.Items[0].PreparedCandidate == nil || out.Items[1].Status != "prepare_failed" || out.Items[1].ErrorMessage != "封面失败" {
		t.Fatalf("unexpected preparation projection: %+v %v", out, err)
	}
	task.Items = out.Items
	task.Degraded = true
	publisher.result = ReplicationPublication{BatchID: 9, Items: []ReplicationPublishItem{{ReplicationPublishPair: ReplicationPublishPair{MediaAccountID: 4, OutputID: first}}}}
	publisher.err = nil
	out, err = prepareReplicationPublication(context.Background(), identity.PublicUser{}, task, publisher)
	if err != nil || len(publisher.input.Pairs) != 1 || !reflect.DeepEqual(publisher.input.Prepared, map[int64]string{first: `{"row":"first"}`}) ||
		out.Items[0].PreparedCandidate != nil || out.Items[1].Status != "dropped" || out.TaskFields["target_count"] != nil {
		t.Fatalf("degrade lost a successful row or changed the target: %+v %+v %v", publisher.input, out, err)
	}
}

func TestReplicationPreparationRetriesSelectedRowWithoutAllowingEarlyPublish(t *testing.T) {
	first, second, third := int64(61), int64(62), int64(63)
	selected, cached := uint64(2), `{"row":"first"}`
	task := model.ReplicationTask{TargetCount: 3, Operation: "retry_compose", OperationItemID: &selected, Status: model.ReplicationComposing, Items: []model.ReplicationItem{
		{ID: 1, MediaAccountID: 4, CompositeOutputID: &first, Status: "composed", PreparedCandidate: &cached},
		{ID: 2, MediaAccountID: 5, CompositeOutputID: &second, Status: "prepare_failed"},
		{ID: 3, MediaAccountID: 6, CompositeOutputID: &third, Status: "prepare_failed"},
	}}
	publisher := &replicationPrepareFixture{result: ReplicationPublication{Prepared: map[int64]ReplicationPrepared{
		first: {Candidate: cached}, second: {Candidate: `{"row":"second"}`},
	}}}
	out, err := prepareReplicationPublication(context.Background(), identity.PublicUser{}, task, publisher)
	if err != nil || !publisher.input.PrepareOnly || len(publisher.input.Pairs) != 2 || publisher.input.Pairs[1].OutputID != second {
		t.Fatalf("retried an unselected row or created a batch early: %+v %v", publisher.input, err)
	}
	if out.TaskFields["status"] != model.ReplicationComposePartial || out.TaskFields["publication_batch_id"] != nil || len(out.Items) != 2 || out.Items[1].Status != "composed" {
		t.Fatalf("unexpected single-row retry projection: %+v", out)
	}
}

func TestReplicationKeepsUncertainPreparationOnSameOperationAndKey(t *testing.T) {
	output := int64(61)
	task := model.ReplicationTask{ID: 2, TargetCount: 1, Status: model.ReplicationComposing, Operation: "prepare_publish", Items: []model.ReplicationItem{
		{ID: 1, MediaAccountID: 4, CompositeOutputID: &output, Status: "composed"},
	}}
	publisher := &replicationPrepareFixture{err: context.DeadlineExceeded}
	out, err := prepareReplicationPublication(context.Background(), identity.PublicUser{}, task, publisher)
	if !errors.Is(err, errReplicationObservationRetry) || out.TaskFields != nil {
		t.Fatalf("unknown batch creation was treated as a terminal row failure: %+v %v", out, err)
	}
	key := publisher.input.RequestKey
	publisher.err = nil
	publisher.result = ReplicationPublication{BatchID: 8, Revision: 1, Items: []ReplicationPublishItem{{ReplicationPublishPair: ReplicationPublishPair{MediaAccountID: 4, OutputID: output}, CoverFileID: 5}}}
	out, err = prepareReplicationPublication(context.Background(), identity.PublicUser{}, task, publisher)
	if err != nil || publisher.input.RequestKey != key || out.TaskFields["publication_batch_revision"] != uint64(1) || out.Items[0].CoverFileID == nil || *out.Items[0].CoverFileID != 5 {
		t.Fatalf("recovery lost batch identity, revision or cover reference: %+v %v", out, err)
	}
}

func TestReplicationKeepsComposeRequestKeyOnAmbiguousProviderError(t *testing.T) {
	if err := classifyReplicationCompositionWrite(context.DeadlineExceeded); !errors.Is(err, errReplicationObservationRetry) {
		t.Fatalf("ambiguous compose write lost its replay fence: %v", err)
	}
	if err := classifyReplicationCompositionWrite(production.ErrComposeTaskNotRetryable); errors.Is(err, errReplicationObservationRetry) {
		t.Fatalf("definitively refused retry would remain queued: %v", err)
	}
}

func TestReplicationSyncReadyPublicationProjectsUpdatedBatchRevision(t *testing.T) {
	batchID, oldRev, outputID := uint64(55), uint64(1), int64(99)
	task := model.ReplicationTask{
		ID: 7, Status: model.ReplicationPublishReady, PublicationBatchID: &batchID, PublicationBatchRevision: &oldRev,
		TargetCount: 1, Revision: 3,
		Items: []model.ReplicationItem{{ID: 1, MediaAccountID: 8, CompositeOutputID: &outputID, Status: "publish_ready", Title: "旧标题"}},
	}
	updated := projectReplicationPublication(task, ReplicationPublication{
		BatchID: batchID, Revision: 2,
		Items: []ReplicationPublishItem{{
			ReplicationPublishPair: ReplicationPublishPair{MediaAccountID: 8, OutputID: outputID},
			Title:                  "就地编辑后的新标题",
			CoverFileID:            77,
		}},
	})
	if updated.TaskFields["publication_batch_revision"] != uint64(2) {
		t.Fatalf("expected updated batch revision 2, got %+v", updated.TaskFields)
	}
	if len(updated.Items) != 1 || updated.Items[0].Title != "就地编辑后的新标题" || updated.Items[0].CoverFileID == nil || *updated.Items[0].CoverFileID != 77 {
		t.Fatalf("expected updated item title and cover, got %+v", updated.Items)
	}
}

type replicationPrepareFixture struct {
	input  ReplicationPublishInput
	result ReplicationPublication
	err    error
}

func (f *replicationPrepareFixture) Prepare(_ context.Context, _ identity.PublicUser, in ReplicationPublishInput) (ReplicationPublication, error) {
	f.input = in
	return f.result, f.err
}
func (*replicationPrepareFixture) Read(context.Context, identity.PublicUser, uint64) (ReplicationPublication, error) {
	return ReplicationPublication{}, errors.New("unexpected batch read")
}
func (*replicationPrepareFixture) Start(context.Context, identity.PublicUser, uint64, uint64, string) error {
	return errors.New("unexpected batch start")
}
