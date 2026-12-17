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

// RefreshMetrics 单作品详情手动点击立即刷新：走同步直拉（不进异步任务队列）。
func RefreshMetrics(ctx context.Context, c *app.RequestContext) {
	a, ok := middleware.AuthenticateRequest(c)
	if !ok {
		return
	}
	id, e := metricID(c)
	if e != nil {
		fail(c, e)
		return
	}
	v, e := service.WiredMetrics().RequestDirect(ctx, a, id, time.Now().UTC())
	if errors.Is(e, service.ErrMetricsPaused) {
		api.FailureNamed(c, 429, 10002, "该账号已触发风控/登录暂停，请人工打开窗口恢复后再刷新", "account_sync_paused")
		return
	}
	if errors.Is(e, service.ErrMetricsCooldown) {
		api.FailureNamed(c, 429, 10003, "刚刚刷新过该作品指标，请稍后再试", "work_metrics_cooldown")
		return
	}
	if errors.Is(e, service.ErrDirectTimeout) {
		api.FailureNamed(c, 503, 10004, "本地 Agent 暂未响应，请确认桌面端在线后重试", "local_agent_timeout")
		return
	}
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
		SupportedPlatforms  []string `json:"supported_platforms"`
		SupportsAccountSync bool     `json:"supports_account_sync"`
	}
	if body := c.Request.Body(); len(body) != 0 && !decodeWorkBody(body, &in) {
		fail(c, service.ErrInvalid)
		return
	}
	if in.SupportsAccountSync {
		v, e := service.WiredMetrics().ClaimAccount(a.User, time.Now().UTC(), in.SupportedPlatforms)
		if e != nil {
			fail(c, e)
			return
		}
		api.Success(c, v)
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

func ReportAccountMetrics(_ context.Context, c *app.RequestContext) {
	a, ok := localagent.AgentAuthFrom(c)
	if !ok {
		return
	}
	accountID, e := strconv.ParseUint(c.Param("media_account_id"), 10, 64)
	if e != nil || accountID == 0 {
		fail(c, service.ErrInvalid)
		return
	}
	var in model.AccountMetricsReport
	if !decodeLargeWorkBody(c.Request.Body(), &in) {
		fail(c, service.ErrInvalid)
		return
	}
	e = service.WiredMetrics().ReportAccount(a.Claims.UserID, accountID, in, time.Now().UTC())
	if errors.Is(e, repository.ErrMetricsLease) {
		api.FailureNamed(c, 409, 10001, "账号指标同步租约已过期", "work_metrics_lease_lost")
		return
	}
	if e != nil {
		fail(c, e)
		return
	}
	api.Success(c, map[string]bool{"accepted": true})
}

func decodeWorkBody(body []byte, out any) bool {
	return decodeBodyBounded(body, 4096, out)
}

func decodeLargeWorkBody(body []byte, out any) bool {
	return decodeBodyBounded(body, 512*1024, out)
}

func decodeBodyBounded(body []byte, maxBytes int, out any) bool {
	if len(body) > maxBytes {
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
