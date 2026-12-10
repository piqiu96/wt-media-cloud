package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	publishmodel "github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	publishing "github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
	work "github.com/wt-media/wt-media-cloud/internal/modules/work/service"
)

type replicationPublisher struct{}

func (replicationPublisher) Prepare(ctx context.Context, a identity.PublicUser, in work.ReplicationPublishInput) (work.ReplicationPublication, error) {
	pairs := make([]publishing.ReplicationPair, 0, len(in.Pairs))
	for _, v := range in.Pairs {
		pairs = append(pairs, publishing.ReplicationPair{MediaAccountID: v.MediaAccountID, OutputID: v.OutputID, PlatformAccountUID: v.PlatformAccountUID})
	}
	prepared := make([]publishing.ReplicationPreparedCandidate, 0, len(in.Prepared))
	for _, pair := range in.Pairs {
		var candidate publishing.ReplicationPreparedCandidate
		if raw := in.Prepared[pair.OutputID]; raw != "" && json.Unmarshal([]byte(raw), &candidate) == nil && candidate.OutputID == pair.OutputID {
			prepared = append(prepared, candidate)
		}
	}
	batch, err := publishing.Wired().PrepareReplicationBatch(ctx, a, publishing.ReplicationBatchInput{Name: in.Name, RequestKey: in.RequestKey, CategoryID: in.CategoryID,
		Platform: in.Platform, OriginalTitle: in.OriginalTitle, AIStyle: in.AIStyle, SourcePublicationID: in.SourcePublicationID,
		CoverMode: in.CoverMode, CoverTemplateID: in.CoverTemplateID, BackgroundImageAssetID: in.BackgroundImageAssetID,
		Pairs: pairs, PreparedCandidates: prepared, PrepareOnly: in.PrepareOnly})
	out := replicationPublication(batch)
	candidates := batch.PreparedCandidates
	var failed *publishing.ReplicationPreparationError
	if errors.As(err, &failed) {
		out.PreparationFailures = make(map[int64]string, len(failed.Failures))
		for id, issues := range failed.Failures {
			if len(issues) > 0 {
				out.PreparationFailures[id] = issues[0].Message
			}
		}
		candidates = failed.PreparedCandidates
		err = errors.Join(work.ErrReplicationContent, err)
	} else if errors.Is(err, publishing.ErrInvalid) || errors.Is(err, publishing.ErrClosed) || errors.Is(err, publishing.ErrOccupied) {
		err = errors.Join(work.ErrReplicationContent, err)
	}
	out.Prepared = make(map[int64]work.ReplicationPrepared, len(candidates))
	for _, candidate := range candidates {
		raw, marshalErr := json.Marshal(candidate)
		if marshalErr != nil {
			return out, marshalErr
		}
		content := candidate.Row.Content
		ids := []int64{content.CoverFileID, content.PortraitCoverFileID, content.SpaceCoverFileID}
		ids = slices.DeleteFunc(ids, func(id int64) bool { return id <= 0 })
		slices.Sort(ids)
		out.Prepared[candidate.OutputID] = work.ReplicationPrepared{Candidate: string(raw), FileIDs: slices.Compact(ids)}
	}
	return out, err
}
func (replicationPublisher) Read(ctx context.Context, a identity.PublicUser, id uint64) (work.ReplicationPublication, error) {
	batch, err := publishing.Wired().ReadReplicationBatch(ctx, a, id)
	return replicationPublication(batch), err
}
func (replicationPublisher) Start(ctx context.Context, a identity.PublicUser, id, expectedRevision uint64, key string) error {
	_, err := publishing.Wired().StartReplicationBatch(ctx, a, id, expectedRevision, key)
	return err
}
func replicationPublication(batch publishing.ReplicationBatch) work.ReplicationPublication {
	out := work.ReplicationPublication{BatchID: batch.BatchID, Revision: batch.Revision, Started: batch.Started, Ended: batch.ExecutionStatus == publishmodel.BatchEnded, Cancelled: batch.ExecutionStatus == publishmodel.BatchCancelled,
		HasException: batch.HasException, PublishedCount: batch.PublishedCount, UnresolvedCount: batch.UnresolvedCount}
	for _, v := range batch.Items {
		out.Items = append(out.Items, work.ReplicationPublishItem{ReplicationPublishPair: work.ReplicationPublishPair{MediaAccountID: v.MediaAccountID, OutputID: v.OutputID},
			Title: v.Title, CoverFileID: v.CoverFileID, PublicationTaskID: v.PublicationTaskID, WorkID: v.WorkID, Status: string(v.Status)})
	}
	return out
}
