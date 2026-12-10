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
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	"github.com/wt-media/wt-media-cloud/internal/modules/localagent"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/repository"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/api"
)

func metricID(c *app.RequestContext) (uint64, error) {
	id, e := strconv.ParseUint(c.Param("id"), 10, 64)
	if e != nil || id == 0 {
		return 0, service.ErrInvalid
	}
	return id, nil
}
func RefreshMetrics(_ context.Context, c *app.RequestContext) {
	a, ok := middleware.AuthenticateRequest(c)
	if !ok {
		return
	}
	id, e := metricID(c)
	if e != nil {
		fail(c, e)
		return
	}
	v, e := service.WiredMetrics().Request(a, id, time.Now().UTC())
	if e != nil {
		fail(c, e)
		return
	}
	api.Success(c, v)
}
func ClaimMetrics(_ context.Context, c *app.RequestContext) {
	a, ok := localagent.AgentAuthFrom(c)
	if !ok {
		return
	}
	var in struct {
		SupportedPlatforms []string `json:"supported_platforms"`
	}
	if body := c.Request.Body(); len(body) != 0 && !decodeWorkBody(body, &in) {
		fail(c, service.ErrInvalid)
		return
	}
	v, e := service.WiredMetrics().Claim(a.User, time.Now().UTC(), in.SupportedPlatforms)
	if e != nil {
		fail(c, e)
		return
	}
	api.Success(c, v)
}
func ReportMetrics(_ context.Context, c *app.RequestContext) {
	a, ok := localagent.AgentAuthFrom(c)
	if !ok {
		return
	}
	id, e := metricID(c)
	if e != nil {
		fail(c, e)
		return
	}
	var in model.MetricsReport
	if !decodeWorkBody(c.Request.Body(), &in) {
		fail(c, service.ErrInvalid)
		return
	}
	v, e := service.WiredMetrics().Report(a.Claims.UserID, id, in, time.Now().UTC())
	if errors.Is(e, repository.ErrMetricsLease) {
		api.FailureNamed(c, 409, 10001, "指标更新已过期，请重新刷新", "work_metrics_lease_lost")
		return
	}
	if e != nil {
		fail(c, e)
		return
	}
	api.Success(c, v)
}

func decodeWorkBody(body []byte, out any) bool {
	if len(body) > 4096 {
		return false
	}
	body = bytes.TrimSpace(body)
	if len(body) == 0 || body[0] != '{' {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	return decoder.Decode(out) == nil && decoder.Decode(new(any)) == io.EOF
}

func BulkRefreshMetrics(_ context.Context, c *app.RequestContext) {
	a, ok := middleware.AuthenticateRequest(c)
	if !ok {
		return
	}
	var in struct {
		WorkIDs []string `json:"work_ids"`
		WorkID  string   `json:"work_id"`
	}
	if !decodeWorkBody(c.Request.Body(), &in) || in.WorkID != "" && in.WorkIDs != nil {
		fail(c, service.ErrInvalid)
		return
	}
	if in.WorkID != "" {
		in.WorkIDs = []string{in.WorkID}
	}
	ids := make([]uint64, 0, len(in.WorkIDs))
	for _, raw := range in.WorkIDs {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 || strconv.FormatUint(id, 10) != raw {
			fail(c, service.ErrInvalid)
			return
		}
		ids = append(ids, id)
	}
	v, err := service.WiredMetrics().RequestBulk(a, ids, time.Now().UTC())
	if err != nil {
		fail(c, err)
		return
	}
	api.Success(c, v)
}

func MetricSnapshots(_ context.Context, c *app.RequestContext) {
	a, ok := middleware.AuthenticateRequest(c)
	if !ok {
		return
	}
	id, err := metricID(c)
	if err != nil {
		fail(c, err)
		return
	}
	points, err := service.Wired().Snapshots(a, id)
	if err != nil {
		fail(c, err)
		return
	}
	api.Success(c, map[string]any{"items": points})
}
