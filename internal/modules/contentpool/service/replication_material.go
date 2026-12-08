package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/contentpool/dto"
	"github.com/wt-media/wt-media-cloud/internal/modules/contentpool/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/contentpool/repository"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
)

func replicationSourceScope(actor identity.PublicUser, teamID identity.TeamID, categoryID identity.CategoryID) error {
	if teamID <= 0 || categoryID <= 0 {
		return ErrInvalidInput
	}
	if actor.ID <= 0 || !actor.CanAccess(actor.ID, &teamID, categoryID) || (actor.Role != identity.RoleAdmin && (actor.TeamID == nil || *actor.TeamID != teamID)) {
		return ErrForbidden
	}
	return nil
}

func ImportReplicationMaterial(ctx context.Context, actor identity.PublicUser, teamID identity.TeamID, categoryID identity.CategoryID, sourceURL string) (int64, error) {
	if err := replicationSourceScope(actor, teamID, categoryID); err != nil {
		return 0, err
	}
	category, found, err := identity.ResolveCategory(categoryID)
	if err != nil {
		return 0, err
	}
	if !found || !category.Enabled || category.Type != identity.CategoryTypeGame {
		return 0, ErrInvalidInput
	}
	return importReplicationMaterial(ctx, actor, teamID, categoryID, sourceURL, douyinClient(), repository.MaterializeReplicationSource)
}

func importReplicationMaterial(ctx context.Context, actor identity.PublicUser, teamID identity.TeamID, categoryID identity.CategoryID, sourceURL string, client manualSearchClient, persist func(model.SourceContent, json.RawMessage) (int64, bool, error)) (int64, error) {
	sourceURL = strings.TrimSpace(sourceURL)
	parsed, err := url.ParseRequestURI(sourceURL)
	if err != nil || parsed.Port() != "" || len(sourceURL) > 2048 {
		return 0, ErrDiscoveryInvalid
	}
	contentID, _, valid := directDouyinTarget(sourceURL)
	if !valid {
		return 0, ErrDiscoveryInvalid
	}
	now := time.Now().UTC()
	input := model.SourceContent{TeamID: teamID, CategoryID: &categoryID, Platform: "douyin", PlatformContentID: contentID, SourceType: "replication", Status: model.StatusPending, CreatedBy: actor.ID, CreatedAt: now, UpdatedAt: now}
	if contentID != "" {
		materialID, found, err := persist(input, nil)
		if found || err != nil {
			return materialID, replicationSourceError(err)
		}
	}
	result, err := searchWithClient(ctx, dto.SearchInput{Platform: input.Platform, Query: sourceURL}, client)
	if err != nil {
		return 0, err
	}
	if len(result.Items) != 1 {
		return 0, ErrNotFound
	}
	item, valid := normalizeImportedResult(result.Items[0])
	if !valid || !isDirectID(item.PlatformContentID) || (contentID != "" && item.PlatformContentID != contentID) {
		return 0, ErrDiscoveryInvalid
	}
	now = time.Now().UTC()
	input.CreatedAt, input.UpdatedAt = now, now
	input.PlatformContentID = item.PlatformContentID
	input.Title = item.Title
	input.Description = item.Description
	input.SourceURL = item.SourceURL
	input.CoverURL = item.CoverURL
	input.AuthorID = item.AuthorID
	input.AuthorSecUID = item.AuthorSecUID
	input.AuthorUID = item.AuthorUID
	input.AuthorHomeURL = item.AuthorHomeURL
	input.AuthorName = item.AuthorName
	input.LikeCount = item.LikeCount
	input.FavoriteCount = item.FavoriteCount
	input.ViewCount = item.ViewCount
	input.CommentCount = item.CommentCount
	input.ShareCount = item.ShareCount
	input.PublishedAt = item.PublishedAt
	if item.MetricsUpdatedAt != nil && !item.MetricsUpdatedAt.After(now) {
		input.MetricsUpdatedAt = item.MetricsUpdatedAt
	}
	raw := item.Raw
	if !json.Valid(raw) {
		raw, err = json.Marshal(item)
		if err != nil {
			return 0, err
		}
	}
	materialID, found, err := persist(input, raw)
	if err == nil && !found {
		err = ErrNotFound
	}
	return materialID, replicationSourceError(err)
}

func CreateReplicationUploadMaterial(actor identity.PublicUser, teamID identity.TeamID, categoryID identity.CategoryID, fileID int64, title string) (int64, error) {
	if err := replicationSourceScope(actor, teamID, categoryID); err != nil {
		return 0, err
	}
	title = limitedString(title, 500)
	if fileID <= 0 || title == "" {
		return 0, ErrInvalidInput
	}
	category, found, err := identity.ResolveCategory(categoryID)
	if err != nil {
		return 0, err
	}
	if !found || !category.Enabled || category.Type != identity.CategoryTypeGame {
		return 0, ErrInvalidInput
	}
	now := time.Now().UTC()
	materialID, found, err := repository.MaterializeReplicationSource(model.SourceContent{
		TeamID: teamID, CategoryID: &categoryID, Platform: "upload", PlatformContentID: fmt.Sprintf("%d:%d", categoryID, fileID), Title: title,
		SourceType: "replication_upload", Status: model.StatusPending, CreatedBy: actor.ID, CreatedAt: now, UpdatedAt: now,
	}, json.RawMessage(`{}`))
	if err == nil && !found {
		err = ErrNotFound
	}
	return materialID, replicationSourceError(err)
}

func replicationSourceError(err error) error {
	if errors.Is(err, repository.ErrReplicationSourceUnavailable) {
		return ErrForbidden
	}
	return err
}
