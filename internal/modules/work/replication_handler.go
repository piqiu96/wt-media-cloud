package work

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/hlog"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	api "github.com/wt-media/wt-media-cloud/internal/shared/api"
	"github.com/wt-media/wt-media-cloud/internal/shared/errcode"
)

func registerReplicationRoutes(h *server.Hertz) {
	const path = "/api/v1/work-replication"
	h.GET(path, replicationHandler(replicationList))
	h.POST(path, replicationHandler(replicationWrite(false)))
	h.GET(path+"/:id", replicationHandler(replicationDetail))
	h.PUT(path+"/:id", replicationHandler(replicationWrite(true)))
	for _, action := range []string{"start", "retry-material", "upload-material", "retry-compose", "degrade-to-publish", "publish", "cancel"} {
		h.POST(path+"/:id/"+action, replicationHandler(replicationAction(action)))
	}
}

func replicationHandler(handle func(*app.RequestContext, identity.PublicUser) (any, error)) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		a, ok := middleware.AuthenticateRequest(c)
		if !ok {
			return
		}
		c.Header("Cache-Control", "private, no-store")
		data, err := handle(c, a)
		if err == nil {
			api.Success(c, data)
			return
		}
		switch {
		case errors.Is(err, service.ErrReplicationCoverTemplate):
			api.FailureNamed(c, 400, errcode.WorkInvalid, service.ErrReplicationCoverTemplate.Error(), "work_replication_invalid")
		case errors.Is(err, service.ErrInvalid):
			api.FailureNamed(c, 400, errcode.WorkInvalid, "请检查复刻任务配置", "work_replication_invalid")
		case errors.Is(err, service.ErrNotFound):
			api.FailureNamed(c, 404, errcode.WorkNotFound, "复刻任务或资源不存在或没有权限", "work_replication_not_found")
		case errors.Is(err, service.ErrReplicationConflict):
			api.FailureNamed(c, 409, errcode.WorkInvalid, "复刻任务阶段已变化，请刷新后重试", "work_replication_conflict")
		default:
			hlog.CtxErrorf(ctx, "module=work action=replication_http method=%s path=%s error=%v", string(c.Method()), string(c.Path()), err)
			api.FailureCode(c, 503, errcode.WorkUnavailable, "复刻任务服务暂不可用", "work_replication_unavailable", nil, true, "retry")
		}
	}
}

func replicationID(c *app.RequestContext) (uint64, error) {
	raw := c.Param("id")
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 || strconv.FormatUint(id, 10) != raw {
		return 0, service.ErrInvalid
	}
	return id, nil
}

func decodeReplication(c *app.RequestContext, out any) bool {
	raw := bytes.TrimSpace(c.Request.Body())
	if len(raw) == 0 || len(raw) > 16384 || raw[0] != '{' {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(out) == nil && d.Decode(new(any)) == io.EOF
}

func replicationList(c *app.RequestContext, a identity.PublicUser) (any, error) {
	f := service.ReplicationFilter{Page: 1, PageSize: 20, Platform: c.Query("platform"), Status: c.Query("status"), Mode: c.Query("mode"), Keyword: c.Query("keyword")}
	for name, dst := range map[string]*int{"page": &f.Page, "page_size": &f.PageSize} {
		if raw := c.Query(name); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil {
				return nil, service.ErrInvalid
			}
			*dst = v
		}
	}
	rows, total, err := service.WiredReplication().List(a, f)
	return map[string]any{"items": rows, "total": total, "page": f.Page, "page_size": f.PageSize}, err
}

func replicationDetail(c *app.RequestContext, a identity.PublicUser) (any, error) {
	id, err := replicationID(c)
	if err != nil {
		return nil, err
	}
	return service.WiredReplication().Get(a, id)
}

func replicationWrite(edit bool) func(*app.RequestContext, identity.PublicUser) (any, error) {
	return func(c *app.RequestContext, a identity.PublicUser) (any, error) {
		var in service.ReplicationInput
		if !decodeReplication(c, &in) {
			return nil, service.ErrInvalid
		}
		now := time.Now().UTC()
		if !edit {
			return service.WiredReplication().Create(a, in, now)
		}
		id, err := replicationID(c)
		if err != nil {
			return nil, err
		}
		return service.WiredReplication().Edit(a, id, in, now)
	}
}

func replicationAction(action string) func(*app.RequestContext, identity.PublicUser) (any, error) {
	return func(c *app.RequestContext, a identity.PublicUser) (any, error) {
		id, err := replicationID(c)
		if err != nil {
			return nil, err
		}
		var in service.ReplicationCommand
		if !decodeReplication(c, &in) {
			return nil, service.ErrInvalid
		}
		return service.WiredReplication().Command(a, id, action, in, time.Now().UTC())
	}
}
