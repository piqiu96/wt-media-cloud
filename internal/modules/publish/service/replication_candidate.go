package service

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/wt-media/wt-media-cloud/internal/config"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
)

func (e *ReplicationPreparationError) addIssue(issue model.BatchIssue) {
	e.Issues = append(e.Issues, issue)
	if outputID, err := strconv.ParseInt(issue.RowKey, 10, 64); err == nil && outputID > 0 {
		e.Failures[outputID] = append(e.Failures[outputID], issue)
		e.PreparedCandidates = slices.DeleteFunc(e.PreparedCandidates, func(c ReplicationPreparedCandidate) bool { return c.OutputID == outputID })
	}
}

func (e *ReplicationPreparationError) record(err error) {
	var rowError *BatchInputError
	if errors.As(err, &rowError) {
		e.addIssue(rowError.Issue)
	}
	e.causes = append(e.causes, err)
}

func (s *Service) replicationRowResources(a identity.PublicUser, platform string, row model.BatchCandidate, accountUID string, inventory batchInventory, occupied bool) error {
	account, err := inventory.account(s, a, row.MediaAccountID)
	if err != nil {
		return batchRowError(row, "media_account_id", "account_unavailable", "发布账号不可用", err)
	}
	if accountUID == "" || account.PlatformAccountID != accountUID {
		return batchRowError(row, "media_account_id", "account_identity_changed", "发布账号的平台身份已变化", ErrInvalid)
	}
	reason, err := accountQualification(a, account, platform, row.CategoryID)
	if err != nil {
		return batchRowError(row, "media_account_id", "account_unavailable", "发布账号不在可用范围内", err)
	}
	if reason != "" {
		return batchRowError(row, "media_account_id", "account_ineligible", reason, ErrInvalid)
	}
	if occupied {
		return batchRowError(row, "composite_output_id", "output_occupied", "成片已被发布流程占用", repository.ErrOccupied)
	}
	output, err := inventory.output(s, a, row.CompositeOutputID)
	if err != nil {
		return batchRowError(row, "composite_output_id", "output_unavailable", "成片不可用", err)
	}
	if output.ID != row.CompositeOutputID || !outputMatches(output, int64(*a.TeamID), row.CategoryID, platform) || !outputReady(output) {
		return batchRowError(row, "composite_output_id", "output_unavailable", "成片状态或所属范围不可发布", ErrInvalid)
	}
	return nil
}

func replicationCandidateBasis(a identity.PublicUser, in ReplicationBatchInput, row model.BatchCandidate, style config.CopyStyle) string {
	// 预设指纹独立于批次名称、行位置和请求键，降量后仍可复用已生成的候选。
	return batchCommandHash(struct {
		TeamID                 identity.TeamID
		OperatorID             identity.UserID
		Platform               string
		OriginalTitle          string
		StyleKey               string
		StyleGuide             string
		SourcePublicationID    uint64
		CoverMode              string
		CoverTemplateID        uint64
		BackgroundImageAssetID uint64
		Pair                   model.BatchPair
	}{*a.TeamID, a.ID, in.Platform, in.OriginalTitle, style.Key, style.Guide, in.SourcePublicationID, in.effectiveCoverMode(), in.CoverTemplateID, in.BackgroundImageAssetID, row.BatchPair})
}

func (s *Service) restoreReplicationCandidate(ctx context.Context, a identity.PublicUser, platform string, row *model.BatchCandidate, cached ReplicationPreparedCandidate, digest string) (bool, error) {
	previous := cached.Row
	if cached.BasisHash != digest || previous.BatchPair != row.BatchPair || previous.RowKey != row.RowKey || previous.InputRevision != row.InputRevision ||
		!validBatchCandidate(previous) || !contentValidFor(platform, previous.Content) {
		return false, nil
	}
	issues, _, err := s.batchCandidateCovers(ctx, a, platform, previous, nil, false)
	if err != nil || len(issues) != 0 {
		return false, err
	}
	row.Content, row.CoverTitle, row.FieldRevisions = previous.Content, previous.CoverTitle, previous.FieldRevisions
	return true, nil
}
