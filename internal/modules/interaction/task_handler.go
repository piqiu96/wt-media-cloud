package interaction

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/hlog"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/localagent"
	api "github.com/wt-media/wt-media-cloud/internal/shared/api"
	"github.com/wt-media/wt-media-cloud/internal/shared/errcode"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
	"gorm.io/gorm"
)

func RegisterTaskRoutes(h *server.Hertz) {
	h.GET("/api/v1/interaction-task", interactionUser(listTasks))
	h.POST("/api/v1/interaction-task", interactionUser(createTaskHandler))
	h.GET("/api/v1/interaction-task/:id", interactionUser(getTaskHandler))
	h.PUT("/api/v1/interaction-task/:id", interactionUser(editTaskHandler))
	for _, action := range []string{"start", "cancel"} {
		h.POST("/api/v1/interaction-task/:id/"+action, interactionUser(changeTaskHandler(action)))
	}
	for _, action := range []string{"retry", "abandon"} {
		h.POST("/api/v1/interaction-task/:id/items/:item_id/"+action, interactionUser(changeTaskHandler(action)))
	}
}

func interactionFailure(c *app.RequestContext, err error) {
	switch {
	case errors.Is(err, ErrInteractionInvalid):
		api.FailureNamed(c, 400, errcode.InteractionInvalid, "请检查互动操作参数", "interaction_invalid")
	case errors.Is(err, ErrInteractionNotFound):
		api.FailureNamed(c, 404, errcode.InteractionNotFound, "互动资源不存在或没有权限", "interaction_not_found")
	case errors.Is(err, ErrInteractionConflict):
		api.FailureNamed(c, 409, errcode.InteractionConflict, "互动任务状态已更新，请重新加载", "interaction_conflict")
	default:
		hlog.CtxErrorf(context.Background(), "module=interaction action=task_http method=%s path=%s error=%v", string(c.Method()), string(c.Path()), err)
		api.FailureCode(c, 503, errcode.InteractionUnavailable, "互动服务暂时无法完成操作", "interaction_unavailable", nil, true, "retry")
	}
}

func respondInteraction(c *app.RequestContext, data any, err error) {
	if err != nil {
		interactionFailure(c, err)
		return
	}
	api.Success(c, data)
}

func writeInteractionSessionFailure(c *app.RequestContext, failure *localagent.SessionFailure) {
	api.FailureCode(c, 401, errcode.Unauthorized, failure.Message, failure.Code, nil, false, failure.RecoveryAction)
}

func respondAgentReport(c *app.RequestContext, data any, err error) {
	if errors.Is(err, ErrInteractionNotFound) || errors.Is(err, ErrInteractionLeaseStale) {
		api.FailureCode(c, 409, errcode.InteractionConflict, "互动执行记录已失效", "STALE_ATTEMPT", nil, false, "reload")
		return
	}
	respondInteraction(c, data, err)
}

func interactionUser(fn func(*app.RequestContext, identity.PublicUser) (any, error)) app.HandlerFunc {
	return func(_ context.Context, c *app.RequestContext) {
		actor, ok := middleware.AuthenticateRequest(c)
		if !ok {
			return
		}
		data, err := fn(c, actor)
		respondInteraction(c, data, err)
	}
}

func decodeInteraction(c *app.RequestContext, dest any) error {
	if len(c.Request.Body()) > 2<<20 {
		return ErrInteractionInvalid
	}
	d := json.NewDecoder(bytes.NewReader(c.Request.Body()))
	d.DisallowUnknownFields()
	if err := d.Decode(dest); err != nil || d.Decode(new(any)) != io.EOF {
		return ErrInteractionInvalid
	}
	return nil
}

func parseInteractionID(value string) (uint64, error) {
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 || value != strconv.FormatUint(id, 10) {
		return 0, ErrInteractionInvalid
	}
	return id, nil
}

func listTasks(c *app.RequestContext, actor identity.PublicUser) (any, error) {
	page, pageSize := 1, 20
	for key, dst := range map[string]*int{"page": &page, "page_size": &pageSize} {
		if value := c.Query(key); value != "" {
			n, err := strconv.ParseInt(value, 10, 32)
			if err != nil || n < 1 || n > 1_000_000 {
				return nil, ErrInteractionInvalid
			}
			*dst = int(n)
		}
	}
	if pageSize > 100 {
		return nil, ErrInteractionInvalid
	}
	q := taskReadScope(database.DB(), actor)
	if p := c.Query("platform"); p != "" {
		if !platform.IsPublishable(p) {
			return nil, ErrInteractionInvalid
		}
		q = q.Where("platform=?", p)
	}
	if status := c.Query("status"); status != "" {
		if !slices.Contains([]string{statusPending, statusQueued, statusRunning, statusHuman, statusCompleted, statusPartial, statusFailed, statusCancelled}, status) {
			return nil, ErrInteractionInvalid
		}
		q = q.Where("status=?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}
	items := []Task{}
	err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error
	return map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize}, err
}

func getTaskHandler(c *app.RequestContext, actor identity.PublicUser) (any, error) {
	id, err := parseInteractionID(c.Param("id"))
	if err != nil {
		return nil, err
	}
	return readTask(database.DB(), actor, id, false)
}

func withTaskTransaction(fn func(*gorm.DB, time.Time) (Task, error)) (Task, error) {
	var task Task
	err := database.DB().Transaction(func(tx *gorm.DB) error {
		var err error
		task, err = fn(tx, time.Now().UTC())
		return err
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	return task, err
}

func createTaskHandler(c *app.RequestContext, actor identity.PublicUser) (any, error) {
	var in TaskInput
	if err := decodeInteraction(c, &in); err != nil {
		return nil, err
	}
	return withTaskTransaction(func(tx *gorm.DB, now time.Time) (Task, error) {
		return CreateTask(tx, actor, in, false, now)
	})
}

func editTaskHandler(c *app.RequestContext, actor identity.PublicUser) (any, error) {
	id, err := parseInteractionID(c.Param("id"))
	var in TaskInput
	if err != nil || decodeInteraction(c, &in) != nil || in.Revision == 0 {
		return nil, ErrInteractionInvalid
	}
	return withTaskTransaction(func(tx *gorm.DB, now time.Time) (Task, error) {
		return editTask(tx, actor, id, in, now)
	})
}

func changeTaskHandler(action string) func(*app.RequestContext, identity.PublicUser) (any, error) {
	return func(c *app.RequestContext, actor identity.PublicUser) (any, error) {
		id, err := parseInteractionID(c.Param("id"))
		var in struct {
			Revision uint64 `json:"revision"`
		}
		if err != nil || decodeInteraction(c, &in) != nil || in.Revision == 0 {
			return nil, ErrInteractionInvalid
		}
		var itemID uint64
		if action == "retry" || action == "abandon" {
			itemID, err = parseInteractionID(c.Param("item_id"))
			if err != nil {
				return nil, err
			}
		}
		return withTaskTransaction(func(tx *gorm.DB, now time.Time) (Task, error) {
			return mutateTask(tx, actor, id, itemID, in.Revision, action, now)
		})
	}
}
