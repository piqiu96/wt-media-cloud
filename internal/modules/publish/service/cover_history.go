package service

import (
	"encoding/json"
	"errors"

	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

// decorateCoverHistory runs after the publication scope check. It adds current
// storage availability without changing the frozen resource snapshot.
func (s *Service) decorateCoverHistory(task *model.Task) error {
	secondaryID, _, _, _, name, ok := secondaryCover(task.Platform, task.Content)
	if !ok {
		return nil
	}
	var snapshot map[string]any
	if err := json.Unmarshal(task.ResourceSnapshot, &snapshot); err != nil {
		return err
	}
	if snapshot == nil {
		return nil
	}
	for key, id := range map[string]int64{"cover": task.CoverFileID, name: secondaryID} {
		path, _ := snapshot[key+"_resource_path"].(string)
		if id == 0 || path == "" {
			continue
		}
		f, err := s.FindCover(id)
		if errors.Is(err, files.ErrNotFound) {
			delete(snapshot, key+"_resource_path")
			continue
		}
		if err != nil {
			return err
		}
		snapshot[key+"_resource_path"] = files.AccessPath(f)
		if f.OriginalRemovalPending || f.ReclaimedObjectKey != nil {
			snapshot[key+"_original_reclaimed"] = true
		}
	}
	out, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	task.ResourceSnapshot = out
	return nil
}
