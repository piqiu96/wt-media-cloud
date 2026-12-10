package interaction

import (
	"context"
	"strings"
	"time"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type commentRepository struct{ db *gorm.DB }

const commentColumns = `c.id, c.work_id, w.title AS work_title, c.platform, c.media_account_id,
	w.account_name, c.author_name, c.content, c.commented_at, c.reply_status, c.is_pinned`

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
	err := q.Select(commentColumns).
		Order("(c.reply_status = 'unreplied') DESC").
		Order("COALESCE(JSON_OVERLAPS(JSON_EXTRACT(w.tags_json, '$[*].tag'), JSON_ARRAY('viral', 'high_potential')), 0) DESC").
		Order("c.commented_at DESC, c.id DESC").
		Offset((f.page - 1) * f.pageSize).Limit(f.pageSize).Find(&out.Items).Error
	return out, err
}

func (r commentRepository) get(ctx context.Context, a identity.PublicUser, id uint64) (Comment, error) {
	var row Comment
	err := scopedCommentWorks(r.comments(ctx).Where("c.is_deleted = ?", false), a, false).
		Select(commentColumns).Where("c.id = ?", id).Take(&row).Error
	return row, err
}

func (r commentRepository) preview(ctx context.Context, workID uint64) (commentPreview, error) {
	var rows []Comment
	var out commentPreview
	err := r.comments(ctx).Select(commentColumns).Where("c.work_id = ? AND c.is_deleted = ?", workID, false).
		Order("c.is_pinned DESC, c.commented_at DESC, c.id DESC").Limit(commentPreviewLimit + 1).Find(&rows).Error
	if err != nil {
		return out, err
	}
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

type commentSyncRequest struct {
	WorkID      uint64 `gorm:"primaryKey;autoIncrement:false"`
	DueAt       time.Time
	RequestedAt time.Time
}

func (r commentRepository) enqueueSync(ctx context.Context, a identity.PublicUser, f commentScope, now time.Time) (int, error) {
	var ids []uint64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := scopedCommentWorks(tx.Table("work AS w"), a, true).Where("w.platform IN ?", platform.Publishable())
		if f.WorkID != 0 {
			q = q.Where("w.id = ?", f.WorkID)
		}
		if f.Platform != "" {
			q = q.Where("w.platform = ?", f.Platform)
		}
		if f.MediaAccountID != 0 {
			q = q.Where("w.media_account_id = ?", f.MediaAccountID)
		}
		const maxManualSyncWorks = 200
		if err := q.Order("w.id DESC").Limit(maxManualSyncWorks).Pluck("w.id", &ids).Error; err != nil || len(ids) == 0 {
			return err
		}
		rows := make([]commentSyncRequest, 0, len(ids))
		for _, id := range ids {
			rows = append(rows, commentSyncRequest{WorkID: id, DueAt: now, RequestedAt: now})
		}
		// 已在执行的租约保留，新的手动请求由 requested_at 区分。
		return tx.Table("comment_sync").Clauses(clause.OnConflict{DoUpdates: clause.Assignments(map[string]any{
			"due_at": gorm.Expr("LEAST(due_at, ?)", now), "requested_at": now,
		})}).CreateInBatches(&rows, 500).Error
	})
	if err != nil {
		return 0, err
	}
	return len(ids), nil
}
