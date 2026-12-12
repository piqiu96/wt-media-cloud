package interaction

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/localagent"
	accounts "github.com/wt-media/wt-media-cloud/internal/modules/mediaaccount/service"
	profiles "github.com/wt-media/wt-media-cloud/internal/modules/profilebinding/service"
	workmodel "github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	work "github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
	"github.com/wt-media/wt-media-cloud/internal/shared/syncstate"
	"gorm.io/gorm"
)

type commentWorkRef struct {
	WorkID               uint64 `json:"work_id,string"`
	PlatformWorkID       string `json:"platform_work_id"`
	PlatformSubmissionID string `json:"platform_submission_id,omitempty"`
	WorkURL              string `json:"work_url,omitempty"`
}

type accountCommentClaim struct {
	Mode                 string           `json:"mode"` // "account_page" | "direct_work"
	MediaAccountID       uint64           `json:"media_account_id,string"`
	Platform             string           `json:"platform"`
	PlatformAccountUID   string           `json:"platform_account_uid"`
	BitMainUserID        string           `json:"bit_main_user_id"`
	BitProfileID         string           `json:"bit_profile_id"`
	LeaseToken           string           `json:"lease_token"`
	WorkID               uint64           `json:"work_id,string,omitempty"`
	PlatformWorkID       string           `json:"platform_work_id,omitempty"`
	PlatformSubmissionID string           `json:"platform_submission_id,omitempty"`
	WorkURL              string           `json:"work_url,omitempty"`
	Works                []commentWorkRef `json:"works,omitempty"`
	RequestedWorkIDs     []string         `json:"requested_work_ids,omitempty"`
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

type accountCommentBatch struct {
	WorkID   uint64        `json:"work_id,string"`
	Complete bool          `json:"complete"`
	Comments []syncComment `json:"comments"`
}

type accountCommentReport struct {
	LeaseToken     string                `json:"lease_token"`
	WorkBatches    []accountCommentBatch `json:"work_batches"`
	FailureCode    string                `json:"failure_code,omitempty"`
	FailureMessage string                `json:"failure_message,omitempty"`
}

func claimSyncHandler(_ context.Context, c *app.RequestContext) {
	auth, _ := localagent.AgentAuthFrom(c)
	in, err := parseClaimOptions(c)
	if err != nil {
		respondInteraction(c, nil, err)
		return
	}
	if in.SettleUnreceived {
		respondInteraction(c, map[string]bool{"settled": true}, nil)
		return
	}
	var failure *localagent.SessionFailure
	auth, failure, err = localagent.CheckDesktopSession(auth.Claims)
	if err != nil {
		respondInteraction(c, nil, err)
		return
	}
	if failure != nil {
		writeInteractionSessionFailure(c, failure)
		return
	}
	if len(in.SupportedPlatforms) == 0 {
		respondInteraction(c, nil, nil)
		return
	}
	value, err := claimAccountCommentSync(database.DB(), auth.User, in.SupportedPlatforms, time.Now().UTC())
	respondInteraction(c, value, err)
}

func reportSyncHandler(_ context.Context, c *app.RequestContext) {
	auth, _ := localagent.AgentAuthFrom(c)
	workID, err := parseInteractionID(c.Param("work_id"))
	var in syncReport
	if err != nil || decodeInteraction(c, &in) != nil {
		respondInteraction(c, nil, ErrInteractionInvalid)
		return
	}
	err = reportDirectCommentSync(database.DB(), auth.Claims.UserID, workID, in, time.Now().UTC())
	respondAgentReport(c, map[string]bool{"accepted": true}, err)
}

func reportAccountSyncHandler(_ context.Context, c *app.RequestContext) {
	auth, _ := localagent.AgentAuthFrom(c)
	accountID, err := parseInteractionID(c.Param("media_account_id"))
	var in accountCommentReport
	if err != nil || decodeInteraction(c, &in) != nil {
		respondInteraction(c, nil, ErrInteractionInvalid)
		return
	}
	err = reportAccountCommentSync(database.DB(), auth.Claims.UserID, accountID, in, time.Now().UTC())
	respondAgentReport(c, map[string]bool{"accepted": true}, err)
}

func resolveAccountProfileForSync(db *gorm.DB, actor identity.PublicUser, mediaAccountID uint64, plat string) (bitProfileID, bitMainUserID, platformAccountUID string, ready bool, err error) {
	account, err := accounts.GetOwnedAccountRecord(actor, strconv.FormatUint(mediaAccountID, 10), db)
	if errors.Is(err, accounts.ErrForbidden) || errors.Is(err, accounts.ErrNotFound) {
		return "", "", "", false, nil
	}
	if err != nil {
		return "", "", "", false, err
	}
	if !account.Enabled || string(account.Platform) != plat || account.BrowserProfileID == "" || account.PlatformAccountID == "" {
		return "", "", "", false, nil
	}
	profile, found, err := profiles.GetProfileInScope(account.BrowserProfileID, db)
	if err != nil {
		return "", "", "", false, err
	}
	if !found || profile.UserID != actor.ID || !profile.Enabled || profile.LocalState != profiles.ProfileActive ||
		profile.ReservedProxyID != "" || profile.CookieOperationID != "" || profile.BitProfileID == "" || profile.BitMainUserID == "" {
		return "", "", "", false, nil
	}
	return profile.BitProfileID, profile.BitMainUserID, account.PlatformAccountID, true, nil
}

// claimAccountCommentSync 优先领取单作品同步直拉请求，其次按账号领取 queued 评论同步（彻底无后台定时轮询）。
func claimAccountCommentSync(db *gorm.DB, actor identity.PublicUser, platforms []string, now time.Time) (*accountCommentClaim, error) {
	if !canExecute(actor) || len(platforms) == 0 || len(actor.CategoryIDs) == 0 {
		return nil, nil
	}
	if direct := syncstate.DefaultDirectBroker().Poll(int64(actor.ID), syncstate.KindComments, platforms); direct != nil {
		return &accountCommentClaim{
			Mode:                 "direct_work",
			MediaAccountID:       direct.MediaAccountID,
			Platform:             direct.Platform,
			PlatformAccountUID:   direct.PlatformAccountUID,
			BitMainUserID:        direct.BitMainUserID,
			BitProfileID:         direct.BitProfileID,
			LeaseToken:           direct.Token,
			WorkID:               direct.WorkID,
			PlatformWorkID:       direct.PlatformWorkID,
			PlatformSubmissionID: direct.PlatformSubmissionID,
			WorkURL:              direct.WorkURL,
		}, nil
	}
	for range 10 {
		// allowDueIdle=false：评论彻底不做后台定时轮询，仅消费进页/手动触发的 queued。
		state, requestedIDs, err := syncstate.ClaimAccount(db, int64(actor.ID), syncstate.KindComments, platforms, false, 120*time.Second, now)
		if err != nil || state == nil {
			return nil, err
		}
		bitProfileID, bitMainUserID, platformUID, ready, err := resolveAccountProfileForSync(db, actor, state.MediaAccountID, state.Platform)
		if err != nil {
			return nil, err
		}
		if !ready {
			_ = syncstate.FailAccount(db, state.MediaAccountID, syncstate.KindComments, *state.LeaseToken, "profile_unavailable", "账号浏览器窗口或绑定暂不可用", nil, now)
			continue
		}
		var recentWorks []workmodel.Work
		if err := db.Where("operator_id=? AND team_id=? AND media_account_id=? AND platform=? AND work_status<>?",
			actor.ID, *actor.TeamID, state.MediaAccountID, state.Platform, workmodel.StatusUnavailable).
			Order("published_at DESC, id DESC").Limit(100).Find(&recentWorks).Error; err != nil {
			return nil, err
		}
		known := make(map[uint64]bool, len(recentWorks))
		for _, w := range recentWorks {
			known[w.ID] = true
		}
		var missingReq []uint64
		for _, reqID := range requestedIDs {
			if !known[reqID] {
				missingReq = append(missingReq, reqID)
			}
		}
		if len(missingReq) > 0 {
			var extra []workmodel.Work
			if err := db.Where("operator_id=? AND media_account_id=? AND id IN ?", actor.ID, state.MediaAccountID, missingReq).Find(&extra).Error; err == nil {
				recentWorks = append(recentWorks, extra...)
			}
		}
		refs := make([]commentWorkRef, 0, len(recentWorks))
		for _, w := range recentWorks {
			refs = append(refs, commentWorkRef{
				WorkID:               w.ID,
				PlatformWorkID:       w.PlatformWorkID,
				PlatformSubmissionID: w.PlatformSubmissionID,
				WorkURL:              w.WorkURL,
			})
		}
		reqStrs := make([]string, 0, len(requestedIDs))
		for _, id := range requestedIDs {
			reqStrs = append(reqStrs, strconv.FormatUint(id, 10))
		}
		return &accountCommentClaim{
			Mode:               "account_page",
			MediaAccountID:     state.MediaAccountID,
			Platform:           state.Platform,
			PlatformAccountUID: platformUID,
			BitMainUserID:      bitMainUserID,
			BitProfileID:       bitProfileID,
			LeaseToken:         *state.LeaseToken,
			Works:              refs,
			RequestedWorkIDs:   reqStrs,
		}, nil
	}
	return nil, nil
}

func validateSyncComments(comments []syncComment, now time.Time) error {
	if comments == nil || len(comments) > 1000 {
		return ErrInteractionInvalid
	}
	seen := make(map[string]bool, len(comments))
	pinned := false
	for _, v := range comments {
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

func upsertWorkComments(tx *gorm.DB, target workmodel.Work, complete bool, comments []syncComment, now time.Time) error {
	id := target.ID
	if complete {
		if err := tx.Table("work_comment").Where("work_id=? AND is_deleted=0", id).Updates(map[string]any{"is_deleted": true, "is_pinned": false}).Error; err != nil {
			return err
		}
	}
	if slices.ContainsFunc(comments, func(c syncComment) bool { return c.IsPinned }) {
		if err := tx.Table("work_comment").Where("work_id=? AND is_pinned=1", id).Update("is_pinned", false).Error; err != nil {
			return err
		}
	}
	const upsertChunkSize = 100
	for start := 0; start < len(comments); start += upsertChunkSize {
		chunk := comments[start:min(start+upsertChunkSize, len(comments))]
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
		args = append(args, complete, complete)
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
	return reprojectComments(tx, id, now)
}

func reportDirectCommentSync(db *gorm.DB, owner int64, workID uint64, in syncReport, now time.Time) error {
	if !validLease(in.LeaseToken) || len(in.FailureCode) > 64 {
		return ErrInteractionInvalid
	}
	if in.FailureCode == "" {
		if err := validateSyncComments(in.Comments, now); err != nil {
			return err
		}
	}
	if !syncstate.DefaultDirectBroker().Has(in.LeaseToken) {
		return ErrInteractionLeaseStale
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		target, err := work.LockInteractionWorkForOwner(tx, owner, workID)
		if err != nil {
			return wrapState(err)
		}
		if in.FailureCode != "" {
			if syncstate.IsRiskError(in.FailureCode, "") {
				_ = syncstate.PauseAccount(tx, syncstate.AccountTarget{
					MediaAccountID: target.MediaAccountID,
					OperatorID:     target.OperatorID,
					TeamID:         target.TeamID,
					Platform:       target.Platform,
				}, in.FailureCode, "抓取评论触发风控或登录失效，已暂停同步与发稿", now)
			}
			return nil
		}
		return upsertWorkComments(tx, target, in.Complete, in.Comments, now)
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		syncstate.DefaultDirectBroker().Complete(in.LeaseToken, nil, err)
		return err
	}
	if in.FailureCode != "" {
		syncstate.DefaultDirectBroker().Complete(in.LeaseToken, nil, errors.New(in.FailureCode))
		return nil
	}
	syncstate.DefaultDirectBroker().Complete(in.LeaseToken, map[string]any{"synced": true, "count": len(in.Comments)}, nil)
	return nil
}

func reportAccountCommentSync(db *gorm.DB, owner int64, mediaAccountID uint64, in accountCommentReport, now time.Time) error {
	if !validLease(in.LeaseToken) || len(in.FailureCode) > 64 || len(in.WorkBatches) > 200 {
		return ErrInteractionInvalid
	}
	if in.FailureCode == "" {
		for _, batch := range in.WorkBatches {
			if batch.WorkID == 0 {
				return ErrInteractionInvalid
			}
			if err := validateSyncComments(batch.Comments, now); err != nil {
				return err
			}
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var state syncstate.AccountSyncState
		if err := tx.Where("media_account_id=? AND sync_kind=? AND operator_id=?", mediaAccountID, syncstate.KindComments, owner).
			Take(&state).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrInteractionLeaseStale
			}
			return err
		}
		if state.LeaseToken == nil || *state.LeaseToken != in.LeaseToken {
			return ErrInteractionLeaseStale
		}
		if in.FailureCode != "" {
			return syncstate.FailAccount(tx, mediaAccountID, syncstate.KindComments, in.LeaseToken, in.FailureCode, in.FailureMessage, nil, now)
		}
		for _, batch := range in.WorkBatches {
			target, err := work.LockInteractionWorkForOwner(tx, owner, batch.WorkID)
			if err != nil {
				if errors.Is(err, work.ErrNotFound) {
					continue
				}
				return wrapState(err)
			}
			if target.MediaAccountID != mediaAccountID {
				continue
			}
			if err := upsertWorkComments(tx, target, batch.Complete, batch.Comments, now); err != nil {
				return err
			}
		}
		// 评论同步不设 next_due_at（彻底无后台定时轮询）。
		return syncstate.CompleteAccount(tx, mediaAccountID, syncstate.KindComments, in.LeaseToken, nil, now)
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
}

func reprojectComments(tx *gorm.DB, id uint64, now time.Time) error {
	var counts struct {
		Total           uint
		Unread          uint
		LastCommentedAt *time.Time
	}
	if err := tx.Table("work_comment").
		Select("COUNT(*) AS total, COALESCE(SUM(reply_status='unreplied'),0) AS unread, MAX(commented_at) AS last_commented_at").
		Where("work_id=? AND is_deleted=0", id).Scan(&counts).Error; err != nil {
		return err
	}
	var pinned struct{ Content string }
	err := tx.Table("work_comment").Select("content").Where("work_id=? AND is_deleted=0 AND is_pinned=1", id).Order("id DESC").Take(&pinned).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	hasPinned := err == nil
	summary := ""
	if hasPinned {
		runes := []rune(strings.TrimSpace(pinned.Content))
		if len(runes) > 100 {
			runes = runes[:100]
		}
		summary = string(runes)
	}
	return work.UpdateCommentProjectionWithLast(tx, id, counts.Total, counts.Unread, hasPinned, summary, counts.LastCommentedAt)
}

// resolveDirectCommentTarget 用于单作品抽屉手动点击立即同步评论。
func resolveDirectCommentTarget(db *gorm.DB, actor identity.PublicUser, workID uint64, now time.Time) (syncstate.DirectRequest, error) {
	if !canExecute(actor) {
		return syncstate.DirectRequest{}, errCommentForbidden
	}
	target, err := resolveTarget(db, actor, workID)
	if err != nil {
		return syncstate.DirectRequest{}, err
	}
	if !platform.IsPublishable(target.Platform) {
		return syncstate.DirectRequest{}, ErrInteractionInvalid
	}
	if paused, _, err := syncstate.IsAccountPaused(db, target.MediaAccountID); err != nil {
		return syncstate.DirectRequest{}, err
	} else if paused {
		return syncstate.DirectRequest{}, errCommentAccountPaused
	}
	_ = config.Get().SConf.SyncPolicy.WithDefaults()
	return syncstate.DirectRequest{
		Kind:                 syncstate.KindComments,
		OperatorID:           int64(actor.ID),
		WorkID:               target.WorkID,
		Platform:             target.Platform,
		PlatformWorkID:       target.PlatformWorkID,
		PlatformSubmissionID: target.PlatformSubmissionID,
		PlatformAccountUID:   target.PlatformAccountUID,
		MediaAccountID:       target.MediaAccountID,
		BitProfileID:         target.BitProfileID,
		BitMainUserID:        target.BitMainUserID,
		WorkURL:              target.WorkURL,
	}, nil
}
