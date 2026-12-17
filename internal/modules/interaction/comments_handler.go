package interaction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/hlog"
	"github.com/wt-media/wt-media-cloud/internal/infra/client/deepseek"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/api"
	"github.com/wt-media/wt-media-cloud/internal/shared/errcode"
	"github.com/wt-media/wt-media-cloud/internal/shared/syncstate"
	"gorm.io/gorm"
)

const commentPath = "/api/v1/comment"

func RegisterCommentRoutes(h *server.Hertz, db *gorm.DB) {
	s := commentService{
		repo: commentRepository{db: db}, createTask: CreateTask,
		generateJSON: func(ctx context.Context, system, user string) (string, error) {
			return deepseek.Get().CompleteJSON(ctx, system, user)
		},
	}
	h.GET(commentPath, s.route(commentService.listHTTP))
	h.GET(commentPath+"/works", s.route(commentService.listWorksHTTP))
	h.POST(commentPath+"/works/:id/sync-now", s.route(commentService.syncWorkDirectHTTP))
	h.POST(commentPath+"/sync", s.route(commentService.syncHTTP))
	h.POST(commentPath+"/batch-action", s.route(commentService.batchHTTP))
	h.POST(commentPath+"/:id/ai-draft", s.route(commentService.draftHTTP))
	h.GET("/api/v1/work/:id/comment-preview", s.route(commentService.previewHTTP))
}

func (s commentService) route(handle func(commentService, context.Context, *app.RequestContext, identity.PublicUser) (any, error)) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		a, ok := middleware.AuthenticateRequest(c)
		if !ok {
			return
		}
		c.Header("Cache-Control", "private, no-store")
		requestService := s
		if requestService.repo.db == nil {
			requestService.repo.db = database.DB()
		}
		data, err := handle(requestService, ctx, c, a)
		if err != nil {
			writeCommentError(ctx, c, err)
			return
		}
		api.Success(c, data)
	}
}

func commentQuery(c *app.RequestContext) (commentFilter, error) {
	f := commentFilter{page: 1, pageSize: commentPageSize, keyword: c.Query("keyword"), replyStatus: c.Query("reply_status")}
	f.Platform = c.Query("platform")
	for _, p := range []struct {
		name string
		dest *uint64
	}{{"work_id", &f.WorkID}, {"media_account_id", &f.MediaAccountID}} {
		if raw, present := c.GetQuery(p.name); present {
			n, err := parseInteractionID(raw)
			if err != nil {
				return f, err
			}
			*p.dest = n
		}
	}
	for _, p := range []struct {
		name string
		dest *int
	}{{"page", &f.page}, {"page_size", &f.pageSize}} {
		if raw, present := c.GetQuery(p.name); present {
			n, err := strconv.Atoi(raw)
			if err != nil || n <= 0 {
				return f, ErrInteractionInvalid
			}
			*p.dest = n
		}
	}
	if raw, present := c.GetQuery("is_pinned"); present {
		if raw != "true" && raw != "false" {
			return f, ErrInteractionInvalid
		}
		pinned := raw == "true"
		f.isPinned = &pinned
	}
	for _, p := range []struct {
		name string
		dest **time.Time
	}{{"commented_from", &f.commentedFrom}, {"commented_to", &f.commentedTo}} {
		if raw, present := c.GetQuery(p.name); present {
			value, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil {
				return f, ErrInteractionInvalid
			}
			utc := value.UTC()
			*p.dest = &utc
		}
	}
	return f, nil
}

func (s commentService) listHTTP(ctx context.Context, c *app.RequestContext, a identity.PublicUser) (any, error) {
	f, err := commentQuery(c)
	if err != nil {
		return nil, err
	}
	return s.list(ctx, a, f)
}

func (s commentService) listWorksHTTP(ctx context.Context, c *app.RequestContext, a identity.PublicUser) (any, error) {
	f, err := commentQuery(c)
	if err != nil {
		return nil, err
	}
	return s.listWorks(ctx, a, f, commentNow())
}

func (s commentService) syncWorkDirectHTTP(ctx context.Context, c *app.RequestContext, a identity.PublicUser) (any, error) {
	id, err := parseInteractionID(c.Param("id"))
	if err != nil {
		return nil, err
	}
	return s.syncWorkDirect(ctx, a, id, commentNow())
}

func (s commentService) syncHTTP(ctx context.Context, c *app.RequestContext, a identity.PublicUser) (any, error) {
	var in struct {
		WorkID         *string  `json:"work_id"`
		WorkIDs        []string `json:"work_ids"`
		Platform       *string  `json:"platform"`
		MediaAccountID *string  `json:"media_account_id"`
	}
	if err := decodeCommentBody(c.Request.Body(), &in); err != nil {
		return nil, err
	}
	var f commentScope
	for _, p := range []struct {
		raw  *string
		dest *uint64
	}{{in.WorkID, &f.WorkID}, {in.MediaAccountID, &f.MediaAccountID}} {
		if p.raw != nil {
			n, err := parseInteractionID(*p.raw)
			if err != nil {
				return nil, err
			}
			*p.dest = n
		}
	}
	var workIDs []uint64
	if len(in.WorkIDs) > 0 {
		if len(in.WorkIDs) > 200 {
			return nil, ErrInteractionInvalid
		}
		workIDs = make([]uint64, 0, len(in.WorkIDs))
		for _, raw := range in.WorkIDs {
			n, err := parseInteractionID(raw)
			if err != nil {
				return nil, err
			}
			workIDs = append(workIDs, n)
		}
	}
	if in.Platform != nil {
		if !commentPlatformSupported(*in.Platform) {
			return nil, ErrInteractionInvalid
		}
		f.Platform = *in.Platform
	}
	return s.enqueueSync(ctx, a, f, workIDs, commentNow())
}

func (s commentService) batchHTTP(ctx context.Context, c *app.RequestContext, a identity.PublicUser) (any, error) {
	var in commentBatchInput
	if err := decodeCommentBody(c.Request.Body(), &in); err != nil {
		return nil, err
	}
	ids, err := s.batchAction(ctx, a, in, commentNow())
	return map[string][]string{"task_ids": ids}, err
}

func (s commentService) draftHTTP(ctx context.Context, c *app.RequestContext, a identity.PublicUser) (any, error) {
	id, err := parseInteractionID(c.Param("id"))
	if err != nil {
		return nil, err
	}
	content, err := s.aiDraft(ctx, a, id)
	return map[string]string{"content": content}, err
}

func (s commentService) previewHTTP(ctx context.Context, c *app.RequestContext, a identity.PublicUser) (any, error) {
	id, err := parseInteractionID(c.Param("id"))
	if err != nil {
		return nil, err
	}
	return s.preview(ctx, a, id)
}

func decodeCommentBody(body []byte, out any) error {
	if len(body) > 2<<20 {
		return ErrInteractionInvalid
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return ErrInteractionInvalid
	}
	for _, value := range fields {
		if bytes.Equal(value, []byte("null")) {
			return ErrInteractionInvalid
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return ErrInteractionInvalid
	}
	return nil
}

func commentNow() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

func writeCommentError(ctx context.Context, c *app.RequestContext, err error) {
	switch {
	case errors.Is(err, ErrInteractionInvalid):
		api.FailureNamed(c, 400, errcode.InteractionInvalid, "请检查评论管理请求参数", "comment_invalid")
	case errors.Is(err, errCommentForbidden):
		api.ForbiddenNamed(c, errcode.Forbidden, "没有权限执行此操作", "comment_forbidden")
	case errors.Is(err, ErrInteractionNotFound):
		api.FailureNamed(c, 404, errcode.InteractionNotFound, "评论或作品不存在或不可访问", "comment_not_found")
	case errors.Is(err, errCommentAccountPaused):
		api.FailureNamed(c, 429, errcode.InteractionConflict, "该账号已触发风控或登录暂停，请先打开窗口恢复后再同步评论", "account_sync_paused")
	case errors.Is(err, syncstate.ErrDirectTimeout):
		api.FailureCode(c, 503, errcode.InteractionUnavailable, "本地 Agent 暂未响应，请确认桌面端在线后重试", "local_agent_timeout", nil, true, "retry")
	case errors.Is(err, ErrInteractionConflict):
		api.ConflictNamed(c, errcode.InteractionConflict, "评论操作请求冲突，请刷新后重试", "comment_conflict")
	default:
		hlog.CtxErrorf(ctx, "module=interaction action=comment_http method=%s path=%s error=%v", string(c.Method()), string(c.Path()), err)
		api.FailureCode(c, 503, errcode.InteractionUnavailable, "评论服务暂不可用，请重试", "comment_unavailable", nil, true, "retry")
	}
}
