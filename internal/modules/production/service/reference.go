package service

import (
	"encoding/json"
	"strconv"

	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/executor"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
	"gorm.io/gorm"
)

func CheckOutputFileReferences(tx *gorm.DB, id int64) error {
	used, err := repository.OutputFileReferenced(tx, id)
	if err != nil {
		return err
	}
	if used {
		return files.ErrInUse
	}
	return nil
}

func ListOutputFileReference(actor identity.PublicUser, id int64) ([]string, error) {
	s := wiredComposeOutputService()
	filter, empty, err := s.outputFilter(actor, ListComposeOutputsInput{})
	if err != nil {
		return nil, err
	}
	if empty {
		return []string{}, nil
	}
	ids, err := repository.OutputFileReferenceIDs(database.DB(), filter, id)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, strconv.FormatInt(id, 10))
	}
	return out, nil
}

func CheckStrategyFileReferences(tx *gorm.DB, id int64) error {
	used, err := repository.StrategyFileReferenced(tx, id)
	if err != nil {
		return err
	}
	if used {
		return files.ErrInUse
	}
	return nil
}

func videoIDs(schema json.RawMessage, groups []model.ComposeOutputSetting) ([]int64, error) {
	var spec struct {
		Properties map[string]struct {
			Resource string `json:"resource_type"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(schema, &spec); err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	var ids []int64
	for key, field := range spec.Properties {
		if field.Resource != "video" {
			continue
		}
		for _, group := range groups {
			value, exists := group.Params[key]
			if !exists {
				continue
			}
			raw, err := json.Marshal(value)
			var id int64
			if err != nil || json.Unmarshal(raw, &id) != nil || id <= 0 {
				return nil, ErrStrategyInvalid
			}
			if !seen[id] {
				ids = append(ids, id)
				seen[id] = true
			}
		}
	}
	return ids, nil
}

func (s *StrategyService) bindVideos(item *model.ComposeStrategy) error {
	template, found, err := s.store.FindTemplate(item.TemplateID, item.TemplateVersion)
	if err != nil {
		return err
	}
	if !found {
		return ErrStrategyTemplateUnavailable
	}
	item.VideoFileIDs, err = videoIDs(template.Schema, item.OutputSettings)
	return err
}

type videoProjection struct {
	team   int64
	ids    []int64
	target *map[int64]model.VideoAsset
}

func loadVideoAssets(rows []videoProjection) error {
	var ids []int64
	for _, row := range rows {
		ids = append(ids, row.ids...)
	}
	videos, err := files.SavedVideos(ids)
	if err != nil {
		return err
	}
	for _, row := range rows {
		assets := map[int64]model.VideoAsset{}
		for _, id := range row.ids {
			file, ok := videos[id]
			if !ok || file.TeamID == nil || *file.TeamID != row.team {
				continue
			}
			var asset model.VideoAsset
			if len(file.Metadata) > 0 {
				if err := json.Unmarshal(file.Metadata, &asset); err != nil {
					return err
				}
			}
			asset.ID, asset.Name, asset.Filename, asset.SizeBytes, asset.ResourcePath = id, file.Name, file.Filename, file.SizeBytes, file.ResourcePath
			assets[id] = asset
		}
		*row.target = assets
	}
	return nil
}

func loadTaskVideos(items []model.ComposeTask) error {
	var rows []videoProjection
	for index := range items {
		task := &items[index]
		definition, err := executor.DeployedDefinition(task.TemplateCode, task.TemplateVersion)
		if err != nil {
			continue
		}
		var params map[string]any
		if err := json.Unmarshal(task.ConfigSnapshot, &params); err != nil {
			return err
		}
		ids, err := videoIDs(definition.Schema, []model.ComposeOutputSetting{{Params: params}})
		if err != nil {
			return err
		}
		rows = append(rows, videoProjection{task.TeamID, ids, &task.VideoAssets})
	}
	return loadVideoAssets(rows)
}
