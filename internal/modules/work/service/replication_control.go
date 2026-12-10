package service

import (
	"slices"
	"strconv"
	"time"

	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/repository"
	"gorm.io/gorm"
)

func (s ReplicationService) Command(a identity.PublicUser, id uint64, action string, in ReplicationCommand, now time.Time) (model.ReplicationTask, error) {
	if !replicationRequestKey(in.RequestKey) || in.ExpectedRevision == 0 || (action == "retry-compose") != (in.ItemID > 0) || (action == "upload-material") != (in.FileID > 0) || in.FileID < 0 {
		return model.ReplicationTask{}, ErrInvalid
	}
	hash, err := repository.ReplicationDigest(struct {
		Action  string
		Command ReplicationCommand
	}{action, in})
	if err != nil {
		return model.ReplicationTask{}, err
	}
	task, err := s.Repo.Change(a, id, in.RequestKey, hash, in.ExpectedRevision, now, func(tx *gorm.DB, current model.ReplicationTask) error {
		return applyReplicationCommand(tx, a, current, action, in, now)
	})
	return s.replicationCoverURLs(task, err)
}

func applyReplicationCommand(tx *gorm.DB, a identity.PublicUser, v model.ReplicationTask, action string, in ReplicationCommand, now time.Time) error {
	next, ok := model.ReplicationTransition(v.Status, action)
	if !ok || v.Operation != "" && !(action == "cancel" && v.Status == model.ReplicationMaterialPreparing) {
		return ErrReplicationConflict
	}
	if action == "start" && v.ContentPreset.EffectiveCoverMode() == model.ReplicationCoverTemplate {
		cover, err := ReadReplicationCoverTemplate(a, v.ContentPreset.CoverTemplateID, v.CategoryID, v.Platform)
		if err != nil {
			return err
		}
		if v.ContentPreset.BackgroundImageAssetID > 0 {
			if cover.Document.BackgroundMode != "business" {
				return ErrInvalid
			}
			if err := ValidateReplicationBackgroundAsset(a, v.ContentPreset.BackgroundImageAssetID, v.CategoryID); err != nil {
				return err
			}
		}
	}
	updates := map[string]any{"status": next, "revision": v.Revision + 1, "updated_at": now, "error_message": ""}
	switch action {
	case "start", "retry-material":
		updates["has_exception"] = false
		updates["operation"] = "material"
	case "upload-material":
		if err := files.LockAvailable(tx, []int64{in.FileID}); err != nil {
			return err
		}
		file, err := files.ReadSavedReference(tx, in.FileID)
		if err != nil {
			return err
		}
		if file.OwnerID != int64(a.ID) || file.TeamID == nil || *file.TeamID != int64(*a.TeamID) || file.Type != "video" || file.UploadedAt == nil || file.SizeBytes <= 0 {
			return ErrInvalid
		}
		updates["uploaded_file_id"] = in.FileID
		updates["material_id"] = nil
		updates["operation"] = "material"
		updates["has_exception"] = false
	case "retry-compose":
		hasFailed := slices.ContainsFunc(v.Items, func(item model.ReplicationItem) bool {
			return item.Status == "compose_failed" || item.Status == "prepare_failed"
		})
		for _, item := range v.Items {
			if item.ID == in.ItemID && (item.Status == "compose_failed" || item.Status == "prepare_failed" || item.Status == "composed" && !hasFailed) {
				updates["operation"] = "retry_compose"
				updates["operation_item_id"] = item.ID
				return tx.Model(&v).Updates(updates).Error
			}
		}
		return ErrReplicationConflict
	case "degrade-to-publish":
		usable := false
		for _, item := range v.Items {
			usable = usable || item.Status == "composed" && item.CompositeOutputID != nil
		}
		if !usable || v.PublicationBatchID != nil {
			return ErrReplicationConflict
		}
		updates["operation"] = "prepare_publish"
		updates["degraded"] = true
	case "publish":
		if v.PublicationBatchID == nil || v.PublicationBatchRevision == nil {
			return ErrReplicationConflict
		}
		updates["operation"] = "publish"
		updates["operation_token"], updates["operation_until"] = nil, nil
	case "cancel":
		updates["operation"] = ""
		return cancelReplication(tx, v, updates)
	}
	return tx.Model(&v).Updates(updates).Error
}

func cancelReplication(tx *gorm.DB, v model.ReplicationTask, updates map[string]any) error {
	if err := repository.ClearReplicationCandidates(tx, v.ID); err != nil {
		return err
	}
	if err := tx.Model(&model.ReplicationItem{}).Where("replication_task_id=? AND status IN ?", v.ID, []string{"pending", "compose_failed", "prepare_failed"}).Update("status", "cancelled").Error; err != nil {
		return err
	}
	return tx.Model(&v).Updates(updates).Error
}

func replicationStageKey(v model.ReplicationTask, stage string) string {
	key, _ := repository.ReplicationDigest([]string{"work-replication", strconv.FormatUint(v.ID, 10), stage})
	return key
}
