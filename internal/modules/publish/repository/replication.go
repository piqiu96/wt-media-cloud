package repository

import (
	"context"
	"database/sql"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"gorm.io/gorm"
)

func (s Store) CreateReplicationBatch(ctx context.Context, batch model.Batch) (model.Batch, error) {
	var stored model.Batch
	err := currentTransaction(s.DB.WithContext(ctx), func(tx *gorm.DB) error {
		s.DB = tx
		var err error
		stored, err = s.CreateBatch(batch)
		if err != nil {
			return err
		}
		// 来源标记和原有批次、文件引用、软预占同事务生效。
		if err := tx.Exec("UPDATE publication_batch SET source_type=?,replication_accounts_json=? WHERE id=?", model.BatchSourceReplication, mustJSON(batch.ReplicationAccounts), stored.ID).Error; err != nil {
			return err
		}
		stored.SourceType = model.BatchSourceReplication
		return nil
	})
	return stored, err
}

func (s Store) ReplicationBatchFacts(ctx context.Context, id uint64) (model.Batch, []model.Task, error) {
	var batch model.Batch
	var tasks []model.Task
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Where("id=? AND source_type=?", id, model.BatchSourceReplication).Take(&batch).Error
		if err != nil {
			return missing(err)
		}
		return tx.Where("batch_id=?", id).Order("task_order,id").Find(&tasks).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return batch, tasks, err
}
