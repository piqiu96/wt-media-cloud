package syncstate

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash/fnv"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	KindMetrics  = "metrics"
	KindComments = "comments"

	StatusIdle    = "idle"
	StatusQueued  = "queued"
	StatusRunning = "running"
	StatusPaused  = "paused"
)

var (
	ErrLeaseStale = errors.New("account sync lease stale")
)

// AccountSyncState 统一记录单账号在 metrics / comments 维度上的同步状态、冷却与风控熔断。
type AccountSyncState struct {
	MediaAccountID       uint64     `gorm:"primaryKey;autoIncrement:false" json:"media_account_id,string"`
	SyncKind             string     `gorm:"primaryKey" json:"sync_kind"`
	OperatorID           int64      `json:"operator_id,string"`
	TeamID               int64      `json:"team_id,string"`
	Platform             string     `json:"platform"`
	Status               string     `json:"status"`
	LastSyncedAt         *time.Time `json:"last_synced_at,omitempty"`
	NextDueAt            *time.Time `json:"next_due_at,omitempty"`
	RequestedWorkIDsJSON []byte     `gorm:"column:requested_work_ids_json" json:"-"`
	LeaseToken           *string    `json:"-"`
	LeaseUntil           *time.Time `json:"-"`
	Failures             uint       `json:"failures"`
	LastErrorCode        *string    `json:"last_error_code,omitempty"`
	LastErrorMessage     *string    `json:"last_error_message,omitempty"`
	PausedReason         *string    `json:"paused_reason,omitempty"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

func (AccountSyncState) TableName() string { return "account_sync_state" }

// StatusView 面向前端列表的精简同步状态视图。
type StatusView struct {
	Status           string     `json:"status"`
	LastSyncedAt     *time.Time `json:"last_synced_at,omitempty"`
	NextDueAt        *time.Time `json:"next_due_at,omitempty"`
	LastErrorCode    string     `json:"last_error_code,omitempty"`
	LastErrorMessage string     `json:"last_error_message,omitempty"`
	PausedReason     string     `json:"paused_reason,omitempty"`
}

func (s AccountSyncState) View() StatusView {
	out := StatusView{Status: s.Status, LastSyncedAt: s.LastSyncedAt}
	if s.Failures > 0 && s.NextDueAt != nil {
		out.NextDueAt = s.NextDueAt
	}
	if s.LastErrorCode != nil {
		out.LastErrorCode = *s.LastErrorCode
	}
	if s.LastErrorMessage != nil {
		out.LastErrorMessage = *s.LastErrorMessage
	}
	if s.PausedReason != nil {
		out.PausedReason = *s.PausedReason
	}
	return out
}

type AccountTarget struct {
	MediaAccountID uint64
	OperatorID     int64
	TeamID         int64
	Platform       string
}

type TriggerSummary struct {
	QueuedAccountIDs   []uint64
	CooldownAccountIDs []uint64
	PausedAccountIDs   []uint64
}

func ParseWorkIDs(raw []byte) []uint64 {
	if len(raw) == 0 {
		return nil
	}
	var ids []uint64
	if err := json.Unmarshal(raw, &ids); err != nil {
		return nil
	}
	return ids
}

func mergeWorkIDs(existing []byte, incoming []uint64) []byte {
	if len(existing) == 0 && len(incoming) == 0 {
		return nil
	}
	merged := append(ParseWorkIDs(existing), incoming...)
	slices.Sort(merged)
	merged = slices.Compact(merged)
	if len(merged) == 0 {
		return nil
	}
	if len(merged) > 200 {
		merged = merged[:200]
	}
	b, _ := json.Marshal(merged)
	return b
}

func newLeaseToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// JitteredBackgroundNext 在 [minDur, maxDur] 之间随机打散下次后台保底时间。
func JitteredBackgroundNext(minDur, maxDur time.Duration, now time.Time) time.Time {
	if maxDur <= minDur {
		return now.Add(minDur)
	}
	spread := uint64(maxDur - minDur)
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return now.Add(minDur + time.Duration(spread/2))
	}
	offset := binary.LittleEndian.Uint64(b[:]) % (spread + 1)
	return now.Add(minDur + time.Duration(offset))
}

// DeterministicInterval 为单账号发稿间隔生成稳定的 base ± jitter 值，避免轮询抖动。
func DeterministicInterval(base, jitter time.Duration, accountID uint64, anchor time.Time) time.Duration {
	if base <= 0 {
		return 0
	}
	if jitter <= 0 {
		return base
	}
	h := fnv.New64a()
	var buf [16]byte
	binary.LittleEndian.PutUint64(buf[:8], accountID)
	binary.LittleEndian.PutUint64(buf[8:], uint64(anchor.Unix()))
	_, _ = h.Write(buf[:])
	span := uint64(jitter)*2 + 1
	offset := int64(h.Sum64()%span) - int64(jitter)
	result := base + time.Duration(offset)
	if result < 0 {
		return 0
	}
	return result
}

// IsRiskError 判断错误码/错误信息是否属于应触发账号级风控熔断的场景。
func IsRiskError(code, msg string) bool {
	c := strings.ToLower(strings.TrimSpace(code))
	switch c {
	case "rate_limited", "risk_control", "account_banned", "auth_expired",
		"account_not_logged_in", "account_auth_expired",
		"platform_captcha_required", "platform_rate_limited", "platform_risk_blocked",
		"publication_account_action_required", "platform_risk_control",
		"bilibili_603", "bilibili_137001", "baidu_20040001":
		return true
	}
	m := strings.ToLower(msg)
	for _, needle := range []string{"603", "137001", "20040001", "封禁", "安全验证", "异常行为", "风控", "验证码", "登录已失效", "未登录"} {
		if strings.Contains(m, needle) {
			return true
		}
	}
	return false
}

func ensureRow(tx *gorm.DB, target AccountTarget, kind string, now time.Time) error {
	row := AccountSyncState{
		MediaAccountID: target.MediaAccountID,
		SyncKind:       kind,
		OperatorID:     target.OperatorID,
		TeamID:         target.TeamID,
		Platform:       target.Platform,
		Status:         StatusIdle,
		UpdatedAt:      now,
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

func shouldSkipPageEnter(row AccountSyncState, ttl time.Duration, now time.Time) bool {
	if row.Status == StatusPaused || row.Status == StatusQueued {
		return true
	}
	if row.Status == StatusRunning && row.LeaseUntil != nil && row.LeaseUntil.After(now) {
		return true
	}
	if row.Failures > 0 && row.NextDueAt != nil && row.NextDueAt.After(now) {
		return true
	}
	if row.LastSyncedAt != nil && now.Sub(*row.LastSyncedAt) < ttl {
		return true
	}
	return false
}

// TriggerPageEnter 进入列表页时按 TTL 自动将已过期的账号标记为 queued（跳过暂停/同步中/失败退避中/未过期账号）。
func TriggerPageEnter(db *gorm.DB, targets []AccountTarget, kind string, ttl time.Duration, now time.Time) ([]uint64, error) {
	if len(targets) == 0 {
		return nil, nil
	}
	seen := make(map[uint64]AccountTarget, len(targets))
	ids := make([]uint64, 0, len(targets))
	for _, t := range targets {
		if t.MediaAccountID == 0 {
			continue
		}
		if _, ok := seen[t.MediaAccountID]; !ok {
			seen[t.MediaAccountID] = t
			ids = append(ids, t.MediaAccountID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	slices.Sort(ids)
	var queued []uint64
	err := db.Transaction(func(tx *gorm.DB) error {
		for _, id := range ids {
			t := seen[id]
			if err := ensureRow(tx, t, kind, now); err != nil {
				return err
			}
			var row AccountSyncState
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("media_account_id=? AND sync_kind=?", id, kind).Take(&row).Error; err != nil {
				return err
			}
			if shouldSkipPageEnter(row, ttl, now) {
				continue
			}
			if err := tx.Model(&row).Updates(map[string]any{
				"operator_id": t.OperatorID,
				"team_id":     t.TeamID,
				"platform":    t.Platform,
				"status":      StatusQueued,
				"lease_token": nil,
				"lease_until": nil,
				"updated_at":  now,
			}).Error; err != nil {
				return err
			}
			queued = append(queued, id)
		}
		return nil
	})
	return queued, err
}

// TriggerManual 手动批量刷新/同步，由 Cloud 硬执行冷却拦截与 paused 拦截，并合并 requested_work_ids_json。
func TriggerManual(
	db *gorm.DB,
	targets []AccountTarget,
	kind string,
	cooldown time.Duration,
	workIDsByAccount map[uint64][]uint64,
	now time.Time,
) (TriggerSummary, error) {
	summary := TriggerSummary{
		QueuedAccountIDs:   []uint64{},
		CooldownAccountIDs: []uint64{},
		PausedAccountIDs:   []uint64{},
	}
	seen := make(map[uint64]AccountTarget, len(targets))
	ids := make([]uint64, 0, len(targets))
	for _, t := range targets {
		if t.MediaAccountID == 0 {
			continue
		}
		if _, ok := seen[t.MediaAccountID]; !ok {
			seen[t.MediaAccountID] = t
			ids = append(ids, t.MediaAccountID)
		}
	}
	slices.Sort(ids)
	err := db.Transaction(func(tx *gorm.DB) error {
		for _, id := range ids {
			t := seen[id]
			if err := ensureRow(tx, t, kind, now); err != nil {
				return err
			}
			var row AccountSyncState
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("media_account_id=? AND sync_kind=?", id, kind).Take(&row).Error; err != nil {
				return err
			}
			if row.Status == StatusPaused {
				summary.PausedAccountIDs = append(summary.PausedAccountIDs, id)
				continue
			}
			merged := mergeWorkIDs(row.RequestedWorkIDsJSON, workIDsByAccount[id])
			if row.Status == StatusRunning && row.LeaseUntil != nil && row.LeaseUntil.After(now) {
				if err := tx.Model(&row).Updates(map[string]any{
					"requested_work_ids_json": merged,
					"updated_at":              now,
				}).Error; err != nil {
					return err
				}
				summary.QueuedAccountIDs = append(summary.QueuedAccountIDs, id)
				continue
			}
			if row.Status == StatusQueued {
				if err := tx.Model(&row).Updates(map[string]any{
					"requested_work_ids_json": merged,
					"updated_at":              now,
				}).Error; err != nil {
					return err
				}
				summary.QueuedAccountIDs = append(summary.QueuedAccountIDs, id)
				continue
			}
			if row.LastSyncedAt != nil && now.Sub(*row.LastSyncedAt) < cooldown {
				summary.CooldownAccountIDs = append(summary.CooldownAccountIDs, id)
				continue
			}
			if err := tx.Model(&row).Updates(map[string]any{
				"operator_id":             t.OperatorID,
				"team_id":                 t.TeamID,
				"platform":                t.Platform,
				"status":                  StatusQueued,
				"requested_work_ids_json": merged,
				"lease_token":             nil,
				"lease_until":             nil,
				"last_error_code":         nil,
				"last_error_message":      nil,
				"updated_at":              now,
			}).Error; err != nil {
				return err
			}
			summary.QueuedAccountIDs = append(summary.QueuedAccountIDs, id)
		}
		return nil
	})
	return summary, err
}

// ClaimAccount 领取一个待同步账号。allowDueIdle=true 仅用于指标的 6h±1h 后台保底；评论同步始终传 false。
func ClaimAccount(
	db *gorm.DB,
	operatorID int64,
	kind string,
	platforms []string,
	allowDueIdle bool,
	leaseTTL time.Duration,
	now time.Time,
) (*AccountSyncState, []uint64, error) {
	if operatorID <= 0 || len(platforms) == 0 {
		return nil, nil, nil
	}
	var claimed *AccountSyncState
	var requested []uint64
	err := db.Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&AccountSyncState{}).
			Where("operator_id=? AND sync_kind=? AND platform IN ?", operatorID, kind, platforms)
		if allowDueIdle {
			q = q.Where("(status=? OR (status=? AND next_due_at IS NOT NULL AND next_due_at<=?) OR (status=? AND (lease_until IS NULL OR lease_until<=?)))",
				StatusQueued, StatusIdle, now, StatusRunning, now)
		} else {
			q = q.Where("(status=? OR (status=? AND (lease_until IS NULL OR lease_until<=?)))",
				StatusQueued, StatusRunning, now)
		}
		var row AccountSyncState
		err := q.Order("status='queued' DESC, COALESCE(next_due_at, updated_at) ASC, media_account_id ASC").
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		token, err := newLeaseToken()
		if err != nil {
			return err
		}
		until := now.Add(leaseTTL)
		if err := tx.Model(&row).Updates(map[string]any{
			"status":      StatusRunning,
			"lease_token": token,
			"lease_until": until,
			"updated_at":  now,
		}).Error; err != nil {
			return err
		}
		row.Status = StatusRunning
		row.LeaseToken = &token
		row.LeaseUntil = &until
		requested = ParseWorkIDs(row.RequestedWorkIDsJSON)
		claimed = &row
		return nil
	})
	return claimed, requested, err
}

func CompleteAccount(tx *gorm.DB, mediaAccountID uint64, kind, leaseToken string, nextDueAt *time.Time, now time.Time) error {
	var row AccountSyncState
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("media_account_id=? AND sync_kind=?", mediaAccountID, kind).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrLeaseStale
		}
		return err
	}
	if row.LeaseToken == nil || *row.LeaseToken != leaseToken {
		return ErrLeaseStale
	}
	return tx.Model(&row).Updates(map[string]any{
		"status":                  StatusIdle,
		"last_synced_at":          now,
		"next_due_at":             nextDueAt,
		"requested_work_ids_json": nil,
		"lease_token":             nil,
		"lease_until":             nil,
		"failures":                0,
		"last_error_code":         nil,
		"last_error_message":      nil,
		"paused_reason":           nil,
		"updated_at":              now,
	}).Error
}

func FailAccount(tx *gorm.DB, mediaAccountID uint64, kind, leaseToken, errCode, errMsg string, retryAt *time.Time, now time.Time) error {
	var row AccountSyncState
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("media_account_id=? AND sync_kind=?", mediaAccountID, kind).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrLeaseStale
		}
		return err
	}
	if row.LeaseToken == nil || *row.LeaseToken != leaseToken {
		return ErrLeaseStale
	}
	msg := truncateRune(errMsg, 240)
	if IsRiskError(errCode, msg) {
		return PauseAccount(tx, AccountTarget{
			MediaAccountID: row.MediaAccountID,
			OperatorID:     row.OperatorID,
			TeamID:         row.TeamID,
			Platform:       row.Platform,
		}, errCode, msg, now)
	}
	if retryAt == nil {
		fallback := now.Add(10 * time.Minute)
		retryAt = &fallback
	}
	return tx.Model(&row).Updates(map[string]any{
		"status":             StatusIdle,
		"next_due_at":        retryAt,
		"lease_token":        nil,
		"lease_until":        nil,
		"failures":           row.Failures + 1,
		"last_error_code":    optionalString(errCode),
		"last_error_message": optionalString(msg),
		"updated_at":         now,
	}).Error
}

// PauseAccount 触发账号级风控熔断：同时暂停该账号的指标与评论同步，并阻止排队发稿继续领取。
func PauseAccount(tx *gorm.DB, target AccountTarget, reason, message string, now time.Time) error {
	if target.MediaAccountID == 0 {
		return nil
	}
	cleanReason := truncateRune(strings.TrimSpace(reason), 64)
	if cleanReason == "" {
		cleanReason = "risk_control"
	}
	cleanMsg := truncateRune(strings.TrimSpace(message), 240)
	if cleanMsg == "" {
		cleanMsg = "账号触发平台风控或登录校验，已暂停发稿与同步，请人工打开窗口处理后恢复"
	}
	for _, kind := range []string{KindMetrics, KindComments} {
		row := AccountSyncState{
			MediaAccountID:   target.MediaAccountID,
			SyncKind:         kind,
			OperatorID:       target.OperatorID,
			TeamID:           target.TeamID,
			Platform:         target.Platform,
			Status:           StatusPaused,
			LastErrorCode:    &cleanReason,
			LastErrorMessage: &cleanMsg,
			PausedReason:     &cleanReason,
			UpdatedAt:        now,
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "media_account_id"}, {Name: "sync_kind"}},
			DoUpdates: clause.Assignments(map[string]any{
				"status":             StatusPaused,
				"lease_token":        nil,
				"lease_until":        nil,
				"last_error_code":    cleanReason,
				"last_error_message": cleanMsg,
				"paused_reason":      cleanReason,
				"updated_at":         now,
			}),
		}).Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

// ResumeAccount 人工恢复账号后，解除指标、评论同步与排队的风控熔断暂停。
func ResumeAccount(tx *gorm.DB, mediaAccountID uint64, now time.Time) error {
	if mediaAccountID == 0 {
		return nil
	}
	return tx.Model(&AccountSyncState{}).
		Where("media_account_id=? AND status=?", mediaAccountID, StatusPaused).
		Updates(map[string]any{
			"status":             StatusIdle,
			"paused_reason":      nil,
			"last_error_code":    nil,
			"last_error_message": nil,
			"failures":           0,
			"updated_at":         now,
		}).Error
}

func IsAccountPaused(tx *gorm.DB, mediaAccountID uint64) (bool, string, error) {
	if mediaAccountID == 0 {
		return false, "", nil
	}
	var row AccountSyncState
	err := tx.Select("status, paused_reason").
		Where("media_account_id=? AND status=?", mediaAccountID, StatusPaused).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	reason := ""
	if row.PausedReason != nil {
		reason = *row.PausedReason
	}
	return true, reason, nil
}

func ListByAccountIDs(db *gorm.DB, accountIDs []uint64, kind string) (map[uint64]AccountSyncState, error) {
	out := make(map[uint64]AccountSyncState, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	var rows []AccountSyncState
	if err := db.Where("media_account_id IN ? AND sync_kind=?", accountIDs, kind).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.MediaAccountID] = r
	}
	return out, nil
}

func optionalString(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func truncateRune(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
