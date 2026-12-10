package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrReplicationConflict = errors.New("replication task revision or state changed")

type ReplicationStore struct{ DB *gorm.DB }
type ReplicationFilter struct {
	Status, Platform, Mode, Keyword string
	Page, PageSize                  int
}

type replicationRequest struct {
	ReplicationTaskID uint64 `gorm:"primaryKey;autoIncrement:false"`
	RequestKey        string `gorm:"primaryKey"`
	RequestHash       string
	CreatedAt         time.Time
}

func (replicationRequest) TableName() string { return "work_replication_request" }

func ReplicationDigest(input any) (string, error) {
	payload, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func CanMutateReplication(a identity.PublicUser) bool {
	return a.ID > 0 && a.TeamID != nil && a.Status == identity.UserStatusEnabled && (a.Role == identity.RoleOperator || a.Role == identity.RoleSeniorOperator)
}

func replicationScope(db *gorm.DB, a identity.PublicUser) *gorm.DB {
	q := db.Model(&model.ReplicationTask{})
	if a.ID <= 0 || a.Status != identity.UserStatusEnabled {
		return q.Where("1=0")
	}
	if a.Role == identity.RoleAdmin {
		return q
	}
	if !CanMutateReplication(a) || len(a.CategoryIDs) == 0 {
		return q.Where("1=0")
	}
	q = q.Where("team_id=? AND category_id IN ?", *a.TeamID, a.CategoryIDs)
	if a.Role == identity.RoleOperator {
		q = q.Where("operator_id=?", a.ID)
	}
	return q
}

func readReplication(db *gorm.DB, a identity.PublicUser, id uint64, lock bool) (model.ReplicationTask, error) {
	var v model.ReplicationTask
	q := replicationScope(db, a).Where("id=?", id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.Take(&v).Error; err != nil {
		return v, replicationNotFound(err)
	}
	err := db.Where("replication_task_id=?", v.ID).Order("item_order").Find(&v.Items).Error
	return v, err
}

func replicationNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

func (s ReplicationStore) Get(a identity.PublicUser, id uint64) (model.ReplicationTask, error) {
	return readReplication(s.DB, a, id, false)
}

func (s ReplicationStore) List(a identity.PublicUser, f ReplicationFilter) ([]model.ReplicationTask, int64, error) {
	q := replicationScope(s.DB, a)
	for col, value := range map[string]string{"status": f.Status, "target_platform": f.Platform, "mode": f.Mode} {
		if value != "" {
			q = q.Where(col+"=?", value)
		}
	}
	if f.Keyword != "" {
		keyword := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(f.Keyword)
		q = q.Where("CAST(id AS CHAR)=? OR name LIKE ? ESCAPE '!'", f.Keyword, "%"+keyword+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	rows := []model.ReplicationTask{}
	err := q.Order("id DESC").Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&rows).Error
	return rows, total, err
}

func (s ReplicationStore) ByRequest(a identity.PublicUser, key, hash string) (model.ReplicationTask, error) {
	var v model.ReplicationTask
	err := replicationScope(s.DB, a).Where("operator_id=? AND request_key=?", a.ID, key).Take(&v).Error
	if err != nil {
		return v, replicationNotFound(err)
	}
	if v.RequestHash != hash {
		return v, ErrReplicationConflict
	}
	return s.Get(a, v.ID)
}

func (s ReplicationStore) Create(a identity.PublicUser, v model.ReplicationTask) (model.ReplicationTask, error) {
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&v).Error; err != nil {
			return err
		}
		return writeReplicationItems(tx, v.ID, v.Items)
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	var dup *mysql.MySQLError
	if errors.As(err, &dup) && dup.Number == 1062 && strings.Contains(dup.Message, "uq_replication_request") {
		return s.ByRequest(a, v.RequestKey, v.RequestHash)
	}
	return v, err
}

func writeReplicationItems(tx *gorm.DB, id uint64, items []model.ReplicationItem) error {
	for i := range items {
		items[i].ReplicationTaskID = id
	}
	return tx.Create(&items).Error
}

func (s ReplicationStore) Change(a identity.PublicUser, id uint64, key, hash string, revision uint64, now time.Time, change func(*gorm.DB, model.ReplicationTask) error) (model.ReplicationTask, error) {
	var out model.ReplicationTask
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		v, err := readReplication(tx, a, id, true)
		if err != nil {
			return err
		}
		if !CanMutateReplication(a) || v.OperatorID != int64(a.ID) || v.TeamID != int64(*a.TeamID) {
			return ErrNotFound
		}
		var receipt replicationRequest
		err = tx.Take(&receipt, "replication_task_id=? AND request_key=?", id, key).Error
		if err == nil {
			if receipt.RequestHash != hash {
				return ErrReplicationConflict
			}
			out = v
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		readOnlyLease := v.Status == model.ReplicationPublishReady && v.Operation == ""
		if v.Revision != revision || !readOnlyLease && v.OperationToken != nil && v.OperationUntil != nil && v.OperationUntil.After(now) {
			return ErrReplicationConflict
		}
		if err = change(tx, v); err != nil {
			return err
		}
		if err = tx.Create(&replicationRequest{ReplicationTaskID: id, RequestKey: key, RequestHash: hash, CreatedAt: now}).Error; err != nil {
			return err
		}
		out, err = readReplication(tx, a, id, false)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	return out, err
}

func EditReplicationDraft(tx *gorm.DB, current, next model.ReplicationTask, now time.Time) error {
	if current.Status != model.ReplicationPending {
		return ErrReplicationConflict
	}
	if err := tx.Where("replication_task_id=?", current.ID).Delete(&model.ReplicationItem{}).Error; err != nil {
		return err
	}
	if err := writeReplicationItems(tx, current.ID, next.Items); err != nil {
		return err
	}
	return tx.Model(&current).Updates(map[string]any{
		"category_id": next.CategoryID, "name": next.Name, "mode": next.Mode, "source_work_id": next.SourceWorkID, "source_url": next.SourceURL, "reference_title": next.ReferenceTitle,
		"target_platform": next.Platform, "compose_strategy_id": next.ComposeStrategyID, "target_count": next.TargetCount, "content_preset_json": replicationJSON(next.ContentPreset), "revision": current.Revision + 1, "updated_at": now,
	}).Error
}

func (s ReplicationStore) CleanupRequests(ctx context.Context, now time.Time) error {
	cutoff := now.Add(-30 * 24 * time.Hour)
	return s.DB.WithContext(ctx).Exec(`DELETE r FROM work_replication_request r
		JOIN work_replication_task t ON t.id=r.replication_task_id
		WHERE t.status IN ('completed','partial_completed','failed','cancelled') AND r.created_at < ?`, cutoff).Error
}

func replicationJSON(preset model.ReplicationPreset) string {
	raw, _ := json.Marshal(preset)
	return string(raw)
}
