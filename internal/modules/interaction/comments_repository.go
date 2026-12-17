package interaction

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
	"github.com/wt-media/wt-media-cloud/internal/shared/syncstate"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type commentRepository struct{ db *gorm.DB }

const commentColumns = `c.id, c.work_id, w.title AS work_title, c.platform, c.media_account_id,
	w.account_name, c.author_name, c.content, c.commented_at, c.reply_status, c.is_pinned, c.platform_comment_id, c.extra_json`

func (r commentRepository) comments(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Table("work_comment AS c").Joins(`JOIN work w ON w.id = c.work_id
		AND w.team_id = c.team_id AND w.operator_id = c.operator_id
		AND w.platform = c.platform AND w.media_account_id = c.media_account_id`)
}

// 类目来自作品，评论归属须与作品一致后才能用于读权限判断。
func scopedCommentWorks(q *gorm.DB, a identity.PublicUser, ownerOnly bool) *gorm.DB {
	if a.Role == identity.RoleAdmin {
		return q
	}
	if ownerOnly || a.Role == identity.RoleSeniorOperator {
		q = q.Where("w.team_id = ?", *a.TeamID)
	}
	if ownerOnly || a.Role == identity.RoleOperator {
		q = q.Where("w.operator_id = ?", a.ID)
	}
	return q.Where("w.category_id IN ?", a.CategoryIDs)
}

var commentKeywordEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

type commentRowDB struct {
	Comment
	ExtraJSON []byte `gorm:"column:extra_json"`
}

func hydrateCommentRows(rows []commentRowDB) []Comment {
	out := make([]Comment, 0, len(rows))
	for _, r := range rows {
		c := r.Comment
		if len(r.ExtraJSON) > 0 {
			var extra struct {
				ParentCommentID string `json:"parent_comment_id"`
			}
			if json.Unmarshal(r.ExtraJSON, &extra) == nil && extra.ParentCommentID != "" {
				c.ParentCommentID = extra.ParentCommentID
			}
		}
		out = append(out, c)
	}
	return out
}

func (r commentRepository) list(ctx context.Context, a identity.PublicUser, f commentFilter) (commentPage, error) {
	q := scopedCommentWorks(r.comments(ctx).Where("c.is_deleted = ?", false), a, false)
	if f.WorkID != 0 {
		q = q.Where("c.work_id = ?", f.WorkID)
	}
	if f.Platform != "" {
		q = q.Where("c.platform = ?", f.Platform)
	}
	if f.MediaAccountID != 0 {
		q = q.Where("c.media_account_id = ?", f.MediaAccountID)
	}
	if f.replyStatus != "" {
		q = q.Where("c.reply_status = ?", f.replyStatus)
	}
	if f.isPinned != nil {
		q = q.Where("c.is_pinned = ?", *f.isPinned)
	}
	if f.keyword != "" {
		pattern := "%" + commentKeywordEscaper.Replace(f.keyword) + "%"
		q = q.Where("(c.content LIKE ? ESCAPE '!' OR c.author_name LIKE ? ESCAPE '!')", pattern, pattern)
	}
	if f.commentedFrom != nil {
		q = q.Where("c.commented_at >= ?", *f.commentedFrom)
	}
	if f.commentedTo != nil {
		q = q.Where("c.commented_at <= ?", *f.commentedTo)
	}
	out := commentPage{Items: []Comment{}}
	if err := q.Count(&out.Total).Error; err != nil || out.Total == 0 {
		return out, err
	}
	var dbRows []commentRowDB
	err := q.Select(commentColumns).
		Order("c.is_pinned DESC").
		Order("(c.reply_status = 'unreplied') DESC").
		Order("COALESCE(JSON_OVERLAPS(JSON_EXTRACT(w.tags_json, '$[*].tag'), JSON_ARRAY('viral', 'high_potential')), 0) DESC").
		Order("c.commented_at DESC, c.id DESC").
		Offset((f.page - 1) * f.pageSize).Limit(f.pageSize).Find(&dbRows).Error
	if err != nil {
		return out, err
	}
	out.Items = hydrateCommentRows(dbRows)
	return out, nil
}

// listWorks 按作品维度聚合评论管理列表，并按 15 分钟 TTL 自动触发当前页过期账号同步。
func (r commentRepository) listWorks(ctx context.Context, a identity.PublicUser, f commentFilter, now time.Time) (commentWorkPage, error) {
	q := scopedCommentWorks(r.db.WithContext(ctx).Table("work AS w"), a, false).
		Where("w.platform IN ?", platform.Publishable())
	if f.WorkID != 0 {
		q = q.Where("w.id = ?", f.WorkID)
	}
	if f.Platform != "" {
		q = q.Where("w.platform = ?", f.Platform)
	}
	if f.MediaAccountID != 0 {
		q = q.Where("w.media_account_id = ?", f.MediaAccountID)
	}
	if f.replyStatus == "unreplied" {
		q = q.Where("w.unread_comment_count > 0")
	} else if f.replyStatus == "replied" {
		q = q.Where("w.comment_count > 0 AND w.unread_comment_count = 0")
	}
	if f.isPinned != nil {
		q = q.Where("w.has_pinned_comment = ?", *f.isPinned)
	}
	if f.keyword != "" {
		pattern := "%" + commentKeywordEscaper.Replace(f.keyword) + "%"
		q = q.Where(`(w.title LIKE ? ESCAPE '!' OR EXISTS (
			SELECT 1 FROM work_comment c WHERE c.work_id = w.id AND c.is_deleted = 0
			AND (c.content LIKE ? ESCAPE '!' OR c.author_name LIKE ? ESCAPE '!')
		))`, pattern, pattern, pattern)
	}
	if f.commentedFrom != nil {
		q = q.Where("w.last_commented_at >= ?", *f.commentedFrom)
	}
	if f.commentedTo != nil {
		q = q.Where("w.last_commented_at <= ?", *f.commentedTo)
	}

	out := commentWorkPage{Items: []CommentWorkRow{}}
	if err := q.Count(&out.Total).Error; err != nil || out.Total == 0 {
		return out, err
	}
	type workRowDB struct {
		CommentWorkRow
		OperatorID int64 `gorm:"column:operator_id"`
		TeamID     int64 `gorm:"column:team_id"`
		CoverID    int64 `gorm:"column:cover_file_id"`
	}
	var rows []workRowDB
	err := q.Select(`w.id AS work_id, w.title, w.platform, w.media_account_id, w.account_name,
		w.work_url, w.cover_file_id, w.cover_resource_path, w.platform_cover_url, w.published_at,
		w.comment_count, w.unread_comment_count, w.has_pinned_comment, w.pinned_comment_summary,
		w.last_commented_at, w.operator_id, w.team_id`).
		Order("(w.unread_comment_count > 0) DESC, COALESCE(w.last_commented_at, w.published_at) DESC, w.id DESC").
		Offset((f.page - 1) * f.pageSize).Limit(f.pageSize).Find(&rows).Error
	if err != nil {
		return out, err
	}

	policy := config.Get().SConf.SyncPolicy.WithDefaults()
	ownedTargets := make([]syncstate.AccountTarget, 0, len(rows))
	allAccountIDs := make([]uint64, 0, len(rows))
	seenAcc := make(map[uint64]bool, len(rows))
	for _, row := range rows {
		if row.MediaAccountID != 0 {
			if !seenAcc[row.MediaAccountID] {
				seenAcc[row.MediaAccountID] = true
				allAccountIDs = append(allAccountIDs, row.MediaAccountID)
			}
			if row.OperatorID == int64(a.ID) && canExecute(a) {
				ownedTargets = append(ownedTargets, syncstate.AccountTarget{
					MediaAccountID: row.MediaAccountID,
					OperatorID:     row.OperatorID,
					TeamID:         row.TeamID,
					Platform:       row.Platform,
				})
			}
		}
	}
	if len(ownedTargets) > 0 {
		_, _ = syncstate.TriggerPageEnter(r.db.WithContext(ctx), ownedTargets, syncstate.KindComments, policy.CommentsPageTTL.Duration, now)
	}
	states, _ := syncstate.ListByAccountIDs(r.db.WithContext(ctx), allAccountIDs, syncstate.KindComments)

	out.Items = make([]CommentWorkRow, 0, len(rows))
	for _, row := range rows {
		item := row.CommentWorkRow
		if row.CoverID > 0 {
			if fRec, fErr := files.ReadSavedReference(r.db.WithContext(ctx), row.CoverID); fErr == nil {
				item.CoverResourcePath = files.AccessPath(fRec)
				item.CoverThumbnailURL = files.ThumbnailURL(fRec)
			}
		}
		if st, ok := states[row.MediaAccountID]; ok {
			v := st.View()
			item.SyncState = &v
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (r commentRepository) get(ctx context.Context, a identity.PublicUser, id uint64) (Comment, error) {
	var row commentRowDB
	err := scopedCommentWorks(r.comments(ctx).Where("c.is_deleted = ?", false), a, false).
		Select(commentColumns).Where("c.id = ?", id).Take(&row).Error
	if err != nil {
		return Comment{}, err
	}
	return hydrateCommentRows([]commentRowDB{row})[0], nil
}

func (r commentRepository) preview(ctx context.Context, workID uint64) (commentPreview, error) {
	var dbRows []commentRowDB
	var out commentPreview
	err := r.comments(ctx).Select(commentColumns).Where("c.work_id = ? AND c.is_deleted = ?", workID, false).
		Order("c.is_pinned DESC, c.commented_at DESC, c.id DESC").Limit(commentPreviewLimit + 1).Find(&dbRows).Error
	if err != nil {
		return out, err
	}
	rows := hydrateCommentRows(dbRows)
	out.Items = make([]Comment, 0, min(len(rows), commentPreviewLimit))
	for _, row := range rows {
		if out.Pinned == nil && row.IsPinned {
			out.Pinned = &row
			continue
		}
		if len(out.Items) < commentPreviewLimit {
			out.Items = append(out.Items, row)
		}
	}
	return out, nil
}

type commentBatchTarget struct {
	ID                uint64
	WorkID            uint64
	Platform          string
	PlatformCommentID string
	IsDeleted         bool
}

func (r commentRepository) batchTargets(ctx context.Context, a identity.PublicUser, ids []uint64) ([]commentBatchTarget, error) {
	var rows []commentBatchTarget
	err := scopedCommentWorks(r.comments(ctx), a, true).
		Select("c.id, c.work_id, c.platform, c.platform_comment_id, c.is_deleted").
		Where("c.id IN ?", ids).Order("c.id").Find(&rows).Error
	return rows, err
}

func (r commentRepository) lockBatchRequests(ctx context.Context, a identity.PublicUser, keys []string) (int, error) {
	var ids []uint64
	err := r.db.WithContext(ctx).Model(&Task{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("operator_id = ? AND request_key IN ?", a.ID, keys).Pluck("id", &ids).Error
	return len(ids), err
}

// enqueueSync 按账号去重入队 account_sync_state（Cloud 硬执行 3 分钟冷却 + 合并选中 work_ids 供漏网补拉）。
func (r commentRepository) enqueueSync(ctx context.Context, a identity.PublicUser, f commentScope, workIDs []uint64, now time.Time) (commentSyncResult, error) {
	out := commentSyncResult{
		QueuedAccountIDs:   []string{},
		CooldownAccountIDs: []string{},
		PausedAccountIDs:   []string{},
	}
	type workRow struct {
		ID             uint64
		MediaAccountID uint64
		OperatorID     int64
		TeamID         int64
		Platform       string
	}
	var works []workRow
	q := scopedCommentWorks(r.db.WithContext(ctx).Table("work AS w"), a, true).
		Select("w.id, w.media_account_id, w.operator_id, w.team_id, w.platform").
		Where("w.platform IN ?", platform.Publishable())
	if len(workIDs) > 0 {
		q = q.Where("w.id IN ?", workIDs)
	} else if f.WorkID != 0 {
		q = q.Where("w.id = ?", f.WorkID)
	}
	if f.Platform != "" {
		q = q.Where("w.platform = ?", f.Platform)
	}
	if f.MediaAccountID != 0 {
		q = q.Where("w.media_account_id = ?", f.MediaAccountID)
	}
	const maxManualSyncWorks = 200
	if err := q.Order("w.id DESC").Limit(maxManualSyncWorks).Find(&works).Error; err != nil || len(works) == 0 {
		return out, err
	}

	targets := make([]syncstate.AccountTarget, 0, len(works))
	workIDsByAcc := make(map[uint64][]uint64)
	for _, w := range works {
		targets = append(targets, syncstate.AccountTarget{
			MediaAccountID: w.MediaAccountID,
			OperatorID:     w.OperatorID,
			TeamID:         w.TeamID,
			Platform:       w.Platform,
		})
		// 仅当用户显式勾选了作品/单作品时，记入 requested_work_ids 供账号页漏网补拉。
		if len(workIDs) > 0 || f.WorkID != 0 {
			workIDsByAcc[w.MediaAccountID] = append(workIDsByAcc[w.MediaAccountID], w.ID)
		}
	}
	policy := config.Get().SConf.SyncPolicy.WithDefaults()
	summary, err := syncstate.TriggerManual(r.db.WithContext(ctx), targets, syncstate.KindComments, policy.CommentsManualCooldown.Duration, workIDsByAcc, now)
	if err != nil {
		return out, err
	}
	queuedSet := make(map[uint64]bool, len(summary.QueuedAccountIDs))
	for _, id := range summary.QueuedAccountIDs {
		queuedSet[id] = true
		out.QueuedAccountIDs = append(out.QueuedAccountIDs, strconv.FormatUint(id, 10))
	}
	for _, id := range summary.CooldownAccountIDs {
		out.CooldownAccountIDs = append(out.CooldownAccountIDs, strconv.FormatUint(id, 10))
	}
	for _, id := range summary.PausedAccountIDs {
		out.PausedAccountIDs = append(out.PausedAccountIDs, strconv.FormatUint(id, 10))
	}
	for _, w := range works {
		if queuedSet[w.MediaAccountID] {
			out.QueuedCount++
		}
	}
	return out, nil
}
