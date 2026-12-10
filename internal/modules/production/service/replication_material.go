package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	contentpool "github.com/wt-media/wt-media-cloud/internal/modules/contentpool/service"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	transfers "github.com/wt-media/wt-media-cloud/internal/modules/filetransfer/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
)

const (
	ReplicationMaterialReady       = "ready"
	ReplicationMaterialPreparing   = "preparing"
	ReplicationMaterialFailed      = "failed"
	ReplicationMaterialUnavailable = "unavailable"
)

type ReplicationMaterial struct {
	MaterialID   int64
	Title        string
	SourceURL    string
	Status       string
	ErrorMessage string
}

func replicationMaterialScope(actor identity.PublicUser, teamID identity.TeamID, categoryID identity.CategoryID) bool {
	return teamID > 0 && categoryID > 0 && actor.ID > 0 && actor.CanAccess(actor.ID, &teamID, categoryID) &&
		(actor.Role == identity.RoleAdmin || (actor.TeamID != nil && *actor.TeamID == teamID))
}

func ResolveReplicationSourceMaterial(ctx context.Context, actor identity.PublicUser, teamID identity.TeamID, categoryID identity.CategoryID, outputID int64, refetch bool) (ReplicationMaterial, error) {
	if outputID <= 0 {
		return ReplicationMaterial{}, ErrInvalidInput
	}
	if !replicationMaterialScope(actor, teamID, categoryID) {
		return ReplicationMaterial{}, ErrForbidden
	}
	output, found, err := (repository.ComposeOutputStore{}).Find(outputID)
	if err != nil {
		return ReplicationMaterial{}, err
	}
	if !found || output.TeamID != int64(teamID) || output.CategoryID != categoryID || !canReadComposeOutput(actor, output) {
		return ReplicationMaterial{}, ErrNotFound
	}
	if output.MaterialID <= 0 {
		return ReplicationMaterial{Status: ReplicationMaterialUnavailable}, nil
	}
	return ResolveReplicationMaterial(ctx, actor, teamID, categoryID, output.MaterialID, refetch)
}

func ResolveReplicationMaterial(ctx context.Context, actor identity.PublicUser, teamID identity.TeamID, categoryID identity.CategoryID, materialID int64, refetch bool) (ReplicationMaterial, error) {
	return newWiredService().resolveReplicationMaterial(ctx, actor, teamID, categoryID, materialID, refetch, func(material model.Material, status model.VideoStatus) (bool, error) {
		return repository.UpdateReplicationMaterialVideoState(material, status, time.Now().UTC())
	})
}

func (s *Service) resolveReplicationMaterial(ctx context.Context, actor identity.PublicUser, teamID identity.TeamID, categoryID identity.CategoryID, materialID int64, refetch bool, markState func(model.Material, model.VideoStatus) (bool, error)) (ReplicationMaterial, error) {
	if materialID <= 0 {
		return ReplicationMaterial{}, ErrInvalidInput
	}
	if !replicationMaterialScope(actor, teamID, categoryID) {
		return ReplicationMaterial{}, ErrForbidden
	}
	material, found, err := s.store.FindMaterial(materialID)
	if err != nil {
		return ReplicationMaterial{}, err
	}
	if !found {
		return ReplicationMaterial{Status: ReplicationMaterialUnavailable}, nil
	}
	if material.TeamID != teamID || material.CategoryID == nil || *material.CategoryID != categoryID {
		return ReplicationMaterial{}, ErrNotFound
	}
	result := ReplicationMaterial{MaterialID: material.ID, Title: material.Title, SourceURL: material.SourceURL, Status: ReplicationMaterialUnavailable}
	if material.Status != model.MaterialAvailable {
		return result, nil
	}
	if material.VideoStatus == model.VideoReady {
		key, _, _, factsErr := videoFacts(material)
		if factsErr == nil {
			exists, err := s.links.ObjectExists(ctx, key)
			if err != nil {
				return ReplicationMaterial{}, err
			}
			if exists {
				result.Status = ReplicationMaterialReady
				return result, nil
			}
		}
	}
	if material.VideoStatus == model.VideoDownloading {
		result.Status = ReplicationMaterialPreparing
		return result, nil
	}
	if material.VideoStatus == model.VideoFailed {
		result.Status, result.ErrorMessage = ReplicationMaterialFailed, material.VideoError
	}
	contentID, parseErr := strconv.ParseInt(strings.TrimSpace(material.PlatformContentID), 10, 64)
	if !refetch || strings.TrimSpace(material.Platform) != "douyin" || parseErr != nil || contentID <= 0 {
		return result, nil
	}
	if material.VideoStatus == model.VideoReady {
		// 先撤销已失效的 ready 投影，避免 Worker 快速失败时因 ready 保护而无法记录失败。
		marked, err := markState(material, model.VideoNotDownloaded)
		if err != nil {
			return ReplicationMaterial{}, err
		}
		return s.resolveReplicationMaterial(ctx, actor, teamID, categoryID, materialID, marked, markState)
	}
	_, err = s.transfers.EnsureMaterialSourcePrepare(transfers.EnsureMaterialSourcePrepareInput{
		TeamID: teamID, AssetID: material.ID, AssetTitle: material.Title, RequestedBy: actor.ID,
	})
	if err != nil {
		return ReplicationMaterial{}, err
	}
	marked, err := markState(material, model.VideoDownloading)
	if err != nil {
		return ReplicationMaterial{}, err
	}
	if !marked {
		return s.resolveReplicationMaterial(ctx, actor, teamID, categoryID, materialID, false, nil)
	}
	result.Status, result.ErrorMessage = ReplicationMaterialPreparing, ""
	return result, nil
}

func BindReplicationUploadMaterial(ctx context.Context, actor identity.PublicUser, teamID identity.TeamID, categoryID identity.CategoryID, fileID int64) (ReplicationMaterial, error) {
	if fileID <= 0 {
		return ReplicationMaterial{}, ErrInvalidInput
	}
	if !replicationMaterialScope(actor, teamID, categoryID) {
		return ReplicationMaterial{}, ErrForbidden
	}
	fileService, err := files.Wired()
	if err != nil {
		return ReplicationMaterial{}, err
	}
	return bindReplicationUploadMaterial(ctx, actor, teamID, fileID, fileService, func(title string) (int64, error) {
		return contentpool.CreateReplicationUploadMaterial(actor, teamID, categoryID, fileID, title)
	}, MarkVideoReady)
}

func bindReplicationUploadMaterial(ctx context.Context, actor identity.PublicUser, teamID identity.TeamID, fileID int64, fileService *files.Service, create func(string) (int64, error), ready func(identity.TeamID, int64, repository.VideoFacts) error) (ReplicationMaterial, error) {
	file, err := fileService.Read(actor, fileID)
	if errors.Is(err, files.ErrNotFound) {
		return ReplicationMaterial{}, ErrNotFound
	}
	if err != nil {
		return ReplicationMaterial{}, err
	}
	var metadata struct {
		OriginType string `json:"origin_type"`
	}
	if file.OwnerID != int64(actor.ID) || file.TeamID == nil || *file.TeamID != int64(teamID) || file.Type != "video" || file.UploadedAt == nil || file.SizeBytes <= 0 ||
		file.ObjectKey == "" || file.OriginalRemovalPending || file.ReclaimedObjectKey != nil ||
		(len(file.MetadataJSON) > 0 && (json.Unmarshal(file.MetadataJSON, &metadata) != nil || (metadata.OriginType != "" && metadata.OriginType != "upload"))) {
		return ReplicationMaterial{}, ErrInvalidInput
	}
	materialID, err := create(file.Name)
	if err != nil {
		return ReplicationMaterial{}, err
	}
	key, err := storage.SourceKey(materialID, file.SHA256, file.Extension)
	if err != nil {
		return ReplicationMaterial{}, err
	}
	// 提升上传文件为独立素材后，文件库删除原上传也不会破坏合成输入。
	copied, err := storage.MigrateVerified(ctx, fileService.Objects, file.ObjectLocation(), key, file.SizeBytes, file.SHA256, true)
	if err != nil {
		return ReplicationMaterial{}, fmt.Errorf("prepare uploaded source: %w", err)
	}
	if err := ready(teamID, materialID, repository.VideoFacts{ObjectKey: copied.Location, SizeBytes: copied.Size, SHA256: copied.SHA256}); err != nil {
		return ReplicationMaterial{}, err
	}
	return ReplicationMaterial{MaterialID: materialID, Title: file.Name, Status: ReplicationMaterialReady}, nil
}
