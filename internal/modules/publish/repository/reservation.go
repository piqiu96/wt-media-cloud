package repository

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"gorm.io/gorm"
)

type batchReservation struct {
	BatchID           *uint64
	Platform          string
	CompositeOutputID int64
	RowKey            string
	CreatedAt         time.Time
}

func (batchReservation) TableName() string { return "publication_batch_reservation" }

// 快速发布也先写入同一个唯一键，在提交前释放事务内的临时记录，避免软硬占用交叉写入。
func acquireReservation(tx *gorm.DB, v batchReservation) error {
	err := tx.Create(&v).Error
	if duplicateIndex(err, "uq_publication_batch_reservation_output") {
		return ErrOccupied
	}
	var constraint *mysql.MySQLError
	if errors.As(err, &constraint) && constraint.Number == 1452 && strings.Contains(constraint.Message, "fk_publication_batch_reservation_output") {
		return ErrConflict
	}
	return err
}

func releaseBatchReservations(tx *gorm.DB, batchID uint64) error {
	return tx.Where("batch_id=?", batchID).Delete(&batchReservation{}).Error
}

func replaceBatchReservations(tx *gorm.DB, batch model.Batch, rows []model.BatchCandidate) error {
	if err := releaseBatchReservations(tx, batch.ID); err != nil {
		return err
	}
	rows = slices.Clone(rows)
	slices.SortFunc(rows, func(a, b model.BatchCandidate) int {
		return cmp.Compare(a.CompositeOutputID, b.CompositeOutputID)
	})
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		if err := acquireReservation(tx, batchReservation{BatchID: &batch.ID, Platform: batch.Platform, CompositeOutputID: row.CompositeOutputID, RowKey: row.RowKey, CreatedAt: time.Now().UTC()}); err != nil {
			return err
		}
		ids = append(ids, row.CompositeOutputID)
	}
	hard, err := (Store{DB: tx}).OccupiedOutputIDs(batch.Platform, ids)
	if err == nil && len(hard) > 0 {
		return ErrOccupied
	}
	return err
}
