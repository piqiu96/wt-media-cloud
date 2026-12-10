package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	replicationLeaseDuration = 5 * time.Minute
	replicationPollCooldown  = 10 * time.Second
	replicationReadyCooldown = 60 * time.Second
)

type ReplicationUpdate struct {
	TaskFields map[string]any
	Items      []model.ReplicationItem
}

func (s ReplicationStore) Claim(ctx context.Context, now time.Time) (model.ReplicationTask, bool, error) {
	var task model.ReplicationTask
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where(`(operation<>'' OR status IN ?) AND
   (operation_until IS NULL OR operation_until<=?)`, []string{model.ReplicationMaterialPreparing, model.ReplicationComposing, model.ReplicationPublishReady, model.ReplicationPublishing}, now).
			Order("updated_at,id").Take(&task).Error
		if err != nil {
			return err
		}
		var secret [32]byte
		if _, err := rand.Read(secret[:]); err != nil {
			return err
		}
		token := hex.EncodeToString(secret[:])
		if err := tx.Model(&task).Updates(map[string]any{"operation_token": token, "operation_until": now.Add(replicationLeaseDuration)}).Error; err != nil {
			return err
		}
		task.OperationToken = &token
		return tx.Where("replication_task_id=?", task.ID).Order("item_order").Find(&task.Items).Error
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return task, false, nil
	}
	return task, err == nil, err
}

func (s ReplicationStore) Complete(ctx context.Context, claimed model.ReplicationTask, out ReplicationUpdate, now time.Time) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var task model.ReplicationTask
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&task, "id=? AND operation_token=? AND revision=?", claimed.ID, claimed.OperationToken, claimed.Revision).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrReplicationConflict
			}
			return err
		}
		updates := out.TaskFields
		if updates == nil {
			updates = make(map[string]any)
		}
		changed := len(updates) != 0 || len(out.Items) != 0
		updates["operation_token"] = nil
		if changed {
			updates["revision"] = task.Revision + 1
			updates["operation_until"] = nil
			updates["updated_at"] = now
		} else if task.Status == model.ReplicationPublishReady && task.Operation == "" {
			updates["operation_until"] = now.Add(replicationReadyCooldown)
		} else {
			updates["operation_until"] = now.Add(replicationPollCooldown)
		}

		var required []int64
		for _, item := range out.Items {
			required = append(required, item.CandidateFileIDs...)
		}
		if len(required) > 0 {
			if err := files.LockAvailable(tx, required); err != nil {
				return err
			}
		}
		for _, item := range out.Items {
			i := slices.IndexFunc(claimed.Items, func(original model.ReplicationItem) bool { return original.ID == item.ID })
			if i < 0 {
				return ErrReplicationConflict
			}
			if item.PreparedCandidate != claimed.Items[i].PreparedCandidate {
				if err := updateReplicationCandidateFiles(tx, item); err != nil {
					return err
				}
			}
			q := tx.Model(&model.ReplicationItem{}).Where("id=? AND replication_task_id=?", item.ID, task.ID).Updates(map[string]any{
				"compose_task_id": item.ComposeTaskID, "composite_output_id": item.CompositeOutputID, "publication_task_id": item.PublicationTaskID, "work_id": item.WorkID,
				"prepared_candidate": item.PreparedCandidate, "status": item.Status, "title": item.Title, "cover_file_id": item.CoverFileID, "video_url": item.VideoURL, "error_message": item.ErrorMessage,
			})
			if q.Error != nil {
				return q.Error
			}
		}
		return tx.Model(&task).Updates(updates).Error
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
}

func (s ReplicationStore) SyncUnleased(ctx context.Context, current model.ReplicationTask, out ReplicationUpdate, now time.Time) error {
	if len(out.TaskFields) == 0 && len(out.Items) == 0 {
		return nil
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var task model.ReplicationTask
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&task, "id=? AND revision=? AND operation='' AND operation_token IS NULL", current.ID, current.Revision).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrReplicationConflict
			}
			return err
		}
		updates := make(map[string]any, len(out.TaskFields)+3)
		for k, v := range out.TaskFields {
			updates[k] = v
		}
		updates["revision"] = task.Revision + 1
		updates["operation_until"] = nil
		updates["updated_at"] = now
		for _, item := range out.Items {
			if !slices.ContainsFunc(current.Items, func(original model.ReplicationItem) bool { return original.ID == item.ID }) {
				return ErrReplicationConflict
			}
			q := tx.Model(&model.ReplicationItem{}).Where("id=? AND replication_task_id=?", item.ID, task.ID).Updates(map[string]any{
				"compose_task_id": item.ComposeTaskID, "composite_output_id": item.CompositeOutputID, "publication_task_id": item.PublicationTaskID, "work_id": item.WorkID,
				"status": item.Status, "title": item.Title, "cover_file_id": item.CoverFileID, "video_url": item.VideoURL, "error_message": item.ErrorMessage,
			})
			if q.Error != nil {
				return q.Error
			}
		}
		return tx.Model(&task).Updates(updates).Error
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
}

func ListWorkFileReferences(db *gorm.DB, a identity.PublicUser, fileID int64) ([]uint64, error) {
	var ids []uint64
	err := (Store{DB: db}).query(Filter{Actor: a}).Where("work.cover_file_id=?", fileID).Order("work.id").Limit(100).Pluck("work.id", &ids).Error
	return ids, err
}

func ListReplicationFileReferences(db *gorm.DB, a identity.PublicUser, fileID int64) ([]uint64, error) {
	var ids []uint64
	err := replicationScope(db, a).
		Where(`(uploaded_file_id=? AND status=?) OR EXISTS (
			SELECT 1 FROM work_replication_item i
			JOIN work_replication_candidate_file f ON f.replication_item_id=i.id
			WHERE i.replication_task_id=work_replication_task.id AND f.file_id=?
		)`, fileID, model.ReplicationMaterialPreparing, fileID).
		Order("id").Limit(100).Pluck("id", &ids).Error
	return ids, err
}

func ReplicationFileReferenced(tx *gorm.DB, id int64) (bool, error) {
	var count int64
	err := tx.Model(&model.ReplicationTask{}).Where("uploaded_file_id=? AND status=?", id, model.ReplicationMaterialPreparing).Count(&count).Error
	if count > 0 || err != nil {
		return count > 0, err
	}
	err = tx.Table("work_replication_candidate_file").Where("file_id=?", id).Count(&count).Error
	return count > 0, err
}

func updateReplicationCandidateFiles(tx *gorm.DB, item model.ReplicationItem) error {
	if err := tx.Exec("DELETE FROM work_replication_candidate_file WHERE replication_item_id=?", item.ID).Error; err != nil {
		return err
	}
	if item.PreparedCandidate == nil {
		return nil
	}
	for _, id := range item.CandidateFileIDs {
		if err := tx.Exec("INSERT INTO work_replication_candidate_file (replication_item_id,file_id) VALUES (?,?)", item.ID, id).Error; err != nil {
			return err
		}
	}
	return nil
}

func ClearReplicationCandidates(tx *gorm.DB, taskID uint64) error {
	if err := tx.Exec(`DELETE f FROM work_replication_candidate_file f JOIN work_replication_item i ON i.id=f.replication_item_id WHERE i.replication_task_id=?`, taskID).Error; err != nil {
		return err
	}
	return tx.Model(&model.ReplicationItem{}).Where("replication_task_id=? AND prepared_candidate IS NOT NULL", taskID).Update("prepared_candidate", nil).Error
}
