package interaction

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/localagent"
	publish "github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
	work "github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type syncRecord struct {
	WorkID         uint64 `gorm:"primaryKey;autoIncrement:false"`
	DueAt          time.Time
	RequestedAt    *time.Time
	LastSyncedAt   *time.Time
	AgentSessionID *string
	LeaseToken     *string
	ProfileUseID   *uint64
	ReportHash     *string
	Failures       uint
}

func (syncRecord) TableName() string { return "comment_sync" }

type syncClaim struct {
	platformTarget
	LeaseToken string `json:"lease_token"`
}
type syncComment struct {
	PlatformCommentID string          `json:"platform_comment_id"`
	AuthorName        string          `json:"author_name"`
	Content           string          `json:"content"`
	CommentedAt       time.Time       `json:"commented_at"`
	ReplyStatus       string          `json:"reply_status"`
	IsPinned          bool            `json:"is_pinned"`
	ExtraJSON         json.RawMessage `json:"extra_json,omitempty"`
}
type syncReport struct {
	LeaseToken  string        `json:"lease_token"`
	Complete    bool          `json:"complete"`
	Comments    []syncComment `json:"comments"`
	FailureCode string        `json:"failure_code,omitempty"`
	SceneClosed bool          `json:"scene_closed"`
}

func claimSyncHandler(_ context.Context, c *app.RequestContext) {
	handleAgentClaim(c, claimSyncKind, func(tx *gorm.DB, actor identity.PublicUser, session string, platforms []string, now time.Time) (any, uint64, string, error) {
		value, err := claimSync(tx, actor, session, platforms, now)
		if err != nil || value == nil {
			return nil, 0, "", err
		}
		return value, value.WorkID, value.LeaseToken, nil
	})
}

func reportSyncHandler(_ context.Context, c *app.RequestContext) {
	auth, _ := localagent.AgentAuthFrom(c)
	workID, err := parseInteractionID(c.Param("work_id"))
	var in syncReport
	if err != nil || decodeInteraction(c, &in) != nil {
		respondInteraction(c, nil, ErrInteractionInvalid)
		return
	}
	err = reportSync(database.DB(), auth.Claims.UserID, workID, in, time.Now().UTC())
	respondAgentReport(c, map[string]bool{"accepted": true}, err)
}

func claimSync(db *gorm.DB, actor identity.PublicUser, session string, platforms []string, now time.Time) (*syncClaim, error) {
	if !canExecute(actor) || session == "" || len(platforms) == 0 || len(actor.CategoryIDs) == 0 {
		return nil, nil
	}
	var candidates []uint64
	err := db.Table("work w").Joins("LEFT JOIN comment_sync s ON w.id=s.work_id").Where(`w.operator_id=? AND w.team_id=? AND w.category_id IN ? AND w.platform IN ?
 AND s.profile_use_id IS NULL AND
 (s.requested_at IS NOT NULL OR s.failures>0 OR w.published_at>=? OR (w.published_at>=? AND
 ('viral' MEMBER OF (w.tags_json->'$[*].tag') OR 'watch' MEMBER OF (w.tags_json->'$[*].tag'))))
 AND (s.due_at IS NULL OR s.due_at<=?)`, actor.ID, *actor.TeamID, actor.CategoryIDs, platforms, now.AddDate(0, 0, -7), now.AddDate(0, 0, -14), now).
		Order("s.requested_at IS NOT NULL DESC,COALESCE(s.due_at,w.published_at),w.id").Limit(100).Pluck("w.id", &candidates).Error
	if err != nil {
		return nil, err
	}
	for _, id := range candidates {
		var result *syncClaim
		err = db.Transaction(func(tx *gorm.DB) error {
			target, err := resolveTarget(tx, actor, id)
			if err != nil {
				return err
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&syncRecord{WorkID: id, DueAt: now}).Error; err != nil {
				return err
			}
			var record syncRecord
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&record, "work_id=?", id).Error; err != nil {
				return err
			}
			if record.ProfileUseID != nil || record.DueAt.After(now) {
				return ErrInteractionBusy
			}
			use, err := takeProfile(tx, target, "comment_sync", now)
			if err != nil {
				return err
			}
			lease, err := newLease()
			if err != nil {
				return err
			}
			if err = tx.Model(&record).Updates(map[string]any{"profile_use_id": use, "lease_token": lease, "agent_session_id": session, "requested_at": nil, "report_hash": nil}).Error; err != nil {
				return err
			}
			result = &syncClaim{target, lease}
			return nil
		})
		if errors.Is(err, ErrInteractionBusy) || errors.Is(err, ErrInteractionNotFound) {
			continue
		}
		if err != nil || result != nil {
			return result, err
		}
	}
	return nil, nil
}

func validateSyncReport(in syncReport, now time.Time) error {
	if !validLease(in.LeaseToken) || in.Comments == nil || len(in.Comments) > 1000 || len(in.FailureCode) > 64 || in.FailureCode != "" && (in.Complete || len(in.Comments) > 0) {
		return ErrInteractionInvalid
	}
	seen := make(map[string]bool, len(in.Comments))
	pinned := false
	for _, v := range in.Comments {
		if !validPlatformID(v.PlatformCommentID) || seen[v.PlatformCommentID] || !utf8.ValidString(v.AuthorName) || utf8.RuneCountInString(v.AuthorName) > 255 ||
			!utf8.ValidString(v.Content) || v.Content == "" || len(v.Content) > 16000 || v.CommentedAt.Year() < 2000 || v.CommentedAt.After(now.Add(time.Hour)) ||
			!slices.Contains([]string{"unreplied", "replied", "ignored"}, v.ReplyStatus) || pinned && v.IsPinned || len(v.ExtraJSON) > 8192 || len(v.ExtraJSON) > 0 && v.ExtraJSON[0] != '{' {
			return ErrInteractionInvalid
		}
		pinned = pinned || v.IsPinned
		seen[v.PlatformCommentID] = true
	}
	return nil
}

func reportSync(db *gorm.DB, owner int64, id uint64, in syncReport, now time.Time) error {
	if err := validateSyncReport(in, now); err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var record syncRecord
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&record, "work_id=?", id).Error; err != nil {
			return wrapState(err)
		}
		if record.LeaseToken == nil || *record.LeaseToken != in.LeaseToken {
			return ErrInteractionLeaseStale
		}
		target, err := work.LockInteractionWorkForOwner(tx, owner, id)
		if err != nil {
			return wrapState(err)
		}
		closed := in.SceneClosed
		in.SceneClosed = false
		hash := hashValue(in)
		if record.ReportHash != nil && *record.ReportHash != hash {
			return ErrInteractionConflict
		}
		if record.ProfileUseID == nil {
			return nil
		}
		next := now.Add(4 * time.Hour)
		updates := map[string]any{"report_hash": hash}
		if record.ReportHash == nil && in.FailureCode == "" {
			if in.Complete {
				if err := tx.Table("work_comment").Where("work_id=? AND is_deleted=0", id).Updates(map[string]any{"is_deleted": true, "is_pinned": false}).Error; err != nil {
					return err
				}
			}
			if slices.ContainsFunc(in.Comments, func(c syncComment) bool { return c.IsPinned }) {
				if err := tx.Table("work_comment").Where("work_id=? AND is_pinned=1", id).Update("is_pinned", false).Error; err != nil {
					return err
				}
			}
			const upsertChunkSize = 100
			for start := 0; start < len(in.Comments); start += upsertChunkSize {
				chunk := in.Comments[start:min(start+upsertChunkSize, len(in.Comments))]
				placeholders := make([]string, 0, len(chunk))
				args := make([]any, 0, len(chunk)*15+2)
				for _, v := range chunk {
					var extra any
					if len(v.ExtraJSON) > 0 {
						extra = string(v.ExtraJSON)
					}
					placeholders = append(placeholders, "(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)")
					args = append(args, target.TeamID, target.OperatorID, id, target.MediaAccountID, target.Platform, v.PlatformCommentID,
						v.AuthorName, v.Content, v.CommentedAt.UTC(), v.ReplyStatus, v.IsPinned, extra, now, now, now)
				}
				args = append(args, in.Complete, in.Complete)
				sqlStmt := `INSERT INTO work_comment (team_id,operator_id,work_id,media_account_id,platform,platform_comment_id,
      author_name,content,commented_at,reply_status,is_pinned,extra_json,synced_at,created_at,updated_at)
      VALUES ` + strings.Join(placeholders, ",") + ` AS incoming
      ON DUPLICATE KEY UPDATE author_name=IF(work_comment.work_id=incoming.work_id,incoming.author_name,work_comment.author_name),
      content=IF(work_comment.work_id=incoming.work_id,incoming.content,work_comment.content),
      commented_at=IF(work_comment.work_id=incoming.work_id,incoming.commented_at,work_comment.commented_at),
      reply_status=IF(work_comment.work_id=incoming.work_id AND (incoming.reply_status='replied' OR
        (? AND incoming.reply_status='unreplied' AND work_comment.reply_status='replied')),incoming.reply_status,work_comment.reply_status),
      is_pinned=IF(work_comment.work_id=incoming.work_id AND (? OR incoming.is_pinned),incoming.is_pinned,work_comment.is_pinned),
      is_deleted=IF(work_comment.work_id=incoming.work_id,0,work_comment.is_deleted),
      extra_json=IF(work_comment.work_id=incoming.work_id,incoming.extra_json,work_comment.extra_json),
      synced_at=IF(work_comment.work_id=incoming.work_id,incoming.synced_at,work_comment.synced_at),
      updated_at=IF(work_comment.work_id=incoming.work_id,incoming.updated_at,work_comment.updated_at)`
				if err := tx.Exec(sqlStmt, args...).Error; err != nil {
					return err
				}
			}
			if err := reprojectComments(tx, id, now); err != nil {
				return err
			}
		}
		if closed {
			if err := publish.CloseInteractionProfile(tx, *record.ProfileUseID, now); err != nil {
				return err
			}
			updates["profile_use_id"] = nil
			if in.Complete {
				updates["last_synced_at"], updates["failures"] = now, 0
			} else {
				updates["failures"] = record.Failures + 1
				next = now.Add(time.Minute * time.Duration(5<<min(record.Failures, 5)))
			}
			if record.RequestedAt != nil {
				next = now
			}
			updates["due_at"] = next
		}
		return tx.Model(&record).Updates(updates).Error
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
}

func reprojectComments(tx *gorm.DB, id uint64, now time.Time) error {
	var counts struct{ Total, Unread uint }
	if err := tx.Table("work_comment").Select("COUNT(*) AS total, COALESCE(SUM(reply_status='unreplied'),0) AS unread").Where("work_id=? AND is_deleted=0", id).Scan(&counts).Error; err != nil {
		return err
	}
	var pin struct{ Content string }
	err := tx.Table("work_comment").Select("content").Where("work_id=? AND is_deleted=0 AND is_pinned=1", id).Order("commented_at DESC,id DESC").Take(&pin).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	summary := []rune(pin.Content)
	return work.UpdateCommentProjection(tx, id, counts.Total, counts.Unread, err == nil, string(summary[:min(300, len(summary))]), now)
}
