package interaction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/hlog"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/api"
	"github.com/wt-media/wt-media-cloud/internal/shared/errcode"
)

const commentTemplatePath = "/api/v1/comment-template"

func RegisterTemplateRoutes(h *server.Hertz) {
	h.GET(commentTemplatePath, templateRoute(templateService.listHTTP))
	h.POST(commentTemplatePath, templateRoute(templateService.createHTTP))
	h.PUT(commentTemplatePath+"/:id", templateRoute(templateService.updateHTTP))
	h.DELETE(commentTemplatePath+"/:id", templateRoute(templateService.deleteHTTP))
	h.POST(commentTemplatePath+"/:id/copy-to-personal", templateRoute(templateService.copyHTTP))
}

func templateRoute(handle func(templateService, context.Context, *app.RequestContext, identity.PublicUser) (any, error)) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		a, ok := middleware.AuthenticateRequest(c)
		if !ok {
			return
		}
		c.Header("Cache-Control", "private, no-store")
		s := templateService{repo: newTemplateRepository(database.DB())}
		data, err := handle(s, ctx, c, a)
		if err != nil {
			writeTemplateError(ctx, c, err)
			return
		}
		api.Success(c, data)
	}
}

func (s templateService) listHTTP(ctx context.Context, c *app.RequestContext, a identity.PublicUser) (any, error) {
	f := templateFilter{scope: c.Query("scope"), platform: c.Query("platform"), templateType: c.Query("template_type")}
	if raw := c.Query("team_id"); raw != "" {
		var err error
		f.teamID, err = parseTemplateDecimal(raw, false)
		if err != nil {
			return nil, err
		}
	}
	if raw := c.Query("category_id"); raw != "" {
		id, err := parseTemplateDecimal(raw, true)
		if err != nil {
			return nil, err
		}
		f.categoryID = &id
	}
	if raw := c.Query("enabled"); raw != "" {
		if raw != "true" && raw != "false" {
			return nil, errTemplateInvalid
		}
		enabled := raw == "true"
		f.enabled = &enabled
	}
	items, err := s.list(ctx, a, f)
	return map[string]any{"items": items, "total": len(items)}, err
}

func (s templateService) createHTTP(ctx context.Context, c *app.RequestContext, a identity.PublicUser) (any, error) {
	var in createTemplateInput
	if err := decodeTemplateInput(c.Request.Body(), &in); err != nil {
		return nil, err
	}
	return s.create(ctx, a, in)
}

func (s templateService) updateHTTP(ctx context.Context, c *app.RequestContext, a identity.PublicUser) (any, error) {
	id, err := parseTemplateDecimal(c.Param("id"), false)
	if err != nil {
		return nil, err
	}
	var in updateTemplateInput
	if err := decodeTemplateInput(c.Request.Body(), &in); err != nil {
		return nil, err
	}
	return s.update(ctx, a, id, in)
}

func (s templateService) deleteHTTP(ctx context.Context, c *app.RequestContext, a identity.PublicUser) (any, error) {
	id, err := parseTemplateDecimal(c.Param("id"), false)
	if err != nil {
		return nil, err
	}
	revision, err := parseTemplateDecimal(c.Query("revision"), false)
	if err != nil {
		return nil, err
	}
	err = s.delete(ctx, a, id, revision)
	return map[string]bool{"deleted": true}, err
}

func (s templateService) copyHTTP(ctx context.Context, c *app.RequestContext, a identity.PublicUser) (any, error) {
	id, err := parseTemplateDecimal(c.Param("id"), false)
	if err != nil {
		return nil, err
	}
	return s.copyToPersonal(ctx, a, id)
}

func decodeTemplateInput(body []byte, dest any) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return errTemplateInvalid
	}
	for _, value := range fields {
		if bytes.Equal(value, []byte("null")) {
			return errTemplateInvalid
		}
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if err := d.Decode(dest); err != nil {
		return errTemplateInvalid
	}
	return nil
}

func parseTemplateDecimal(raw string, allowZero bool) (uint64, error) {
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || (!allowZero && n == 0) || strconv.FormatUint(n, 10) != raw {
		return 0, errTemplateInvalid
	}
	return n, nil
}

func writeTemplateError(ctx context.Context, c *app.RequestContext, err error) {
	switch {
	case errors.Is(err, errTemplateInvalid):
		api.FailureNamed(c, 400, errcode.InvalidParams, "请检查评论模板参数", "comment_template_invalid")
	case errors.Is(err, errTemplateForbidden):
		api.ForbiddenNamed(c, errcode.Forbidden, "没有权限执行此操作", "comment_template_forbidden")
	case errors.Is(err, errTemplateNotFound):
		api.FailureNamed(c, 404, errcode.CommentTemplateNotFound, "评论模板不存在或不可访问", "comment_template_not_found")
	case errors.Is(err, errTemplateConflict):
		api.ConflictNamed(c, errcode.CommentTemplateConflict, "评论模板已变更，请刷新后重试", "comment_template_revision_conflict")
	default:
		hlog.CtxErrorf(ctx, "module=interaction action=comment_template_http method=%s path=%s error=%v", string(c.Method()), string(c.Path()), err)
		api.InternalError(c, "评论模板服务内部错误")
	}
}
