package production

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/wt-media/wt-media-cloud/internal/infra/media"
	"strconv"
	"strings"
	"time"

	hertzapp "github.com/cloudwego/hertz/pkg/app"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	identityservice "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
	productionservice "github.com/wt-media/wt-media-cloud/internal/modules/production/service"
	api "github.com/wt-media/wt-media-cloud/internal/shared/api"
)

func actor(c *hertzapp.RequestContext) (identityservice.PublicUser, bool) {
	return middleware.AuthenticateRequest(c)
}

func materialID(c *hertzapp.RequestContext) (int64, bool) {
	value, err := strconv.ParseInt(c.Param("material_id"), 10, 64)
	if err != nil || value <= 0 {
		api.BadRequest(c, 15001, "素材 ID 无效")
		return 0, false
	}
	return value, true
}

func usageID(c *hertzapp.RequestContext) (int64, bool) {
	value, err := strconv.ParseInt(c.Param("usage_id"), 10, 64)
	if err != nil || value <= 0 {
		api.BadRequest(c, 15004, "我的素材关系 ID 无效")
		return 0, false
	}
	return value, true
}

// parseComposeListScope reads the optional team/operator narrowing the task and
// output lists share. It parses only; the service decides whether this actor
// may use the combination and answers its own sentinel.
func parseComposeListScope(c *hertzapp.RequestContext) (int64, int64, string, error) {
	var teamID, operatorID int64
	if raw := strings.TrimSpace(c.Query("team_id")); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value <= 0 {
			return 0, 0, "", errors.New("team_id 无效")
		}
		teamID = value
	}
	if raw := strings.TrimSpace(c.Query("operator_id")); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value <= 0 {
			return 0, 0, "", errors.New("operator_id 无效")
		}
		operatorID = value
	}
	scope := strings.TrimSpace(c.Query("operator_scope"))
	if scope != "" && scope != "mine" && scope != "team" && scope != "all" {
		return 0, 0, "", errors.New("operator_scope 无效")
	}
	return teamID, operatorID, scope, nil
}

const materialCategoryFilterLimit = 50

// parseMaterialListFilter reads the library's filters. The service still owns
// the scope decision; this only turns the query string into typed values and
// refuses shapes that cannot mean anything.
func parseMaterialListFilter(c *hertzapp.RequestContext) (repository.MaterialFilter, error) {
	categoryID, err := parseOptionalCategoryID(c.Query("category_id"))
	if err != nil {
		return repository.MaterialFilter{}, errors.New("category_id 无效")
	}
	filter := repository.MaterialFilter{
		Aspect:      media.Aspect(c.Query("aspect")),
		UsageStatus: strings.TrimSpace(c.Query("usage_status")),
		Search:      strings.TrimSpace(c.Query("search")),
		Platform:    strings.TrimSpace(c.Query("platform")),
		CategoryID:  categoryID,
		VideoStatus: strings.TrimSpace(c.Query("video_status")),
		SortBy:      strings.TrimSpace(c.Query("sort_by")),
		SortOrder:   strings.TrimSpace(c.Query("sort_order")),
	}
	if filter.Aspect != "" && !media.ValidAssetAspect(filter.Aspect) {
		return filter, errors.New("aspect 无效")
	}
	if filter.Platform != "" && filter.Platform != "douyin" {
		return repository.MaterialFilter{}, errors.New("platform 无效")
	}
	if raw := strings.TrimSpace(c.Query("team_id")); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value <= 0 {
			return repository.MaterialFilter{}, errors.New("team_id 无效")
		}
		teamID := identityservice.TeamID(value)
		filter.TeamID = &teamID
	}
	if raw := strings.TrimSpace(c.Query("category_ids")); raw != "" {
		seen := make(map[identityservice.CategoryID]struct{})
		for _, part := range strings.Split(raw, ",") {
			categoryID, err := parseOptionalCategoryID(part)
			if err != nil {
				return repository.MaterialFilter{}, errors.New("category_ids 无效")
			}
			if categoryID <= 0 {
				continue
			}
			if _, ok := seen[categoryID]; ok {
				continue
			}
			seen[categoryID] = struct{}{}
			filter.CategoryIDs = append(filter.CategoryIDs, categoryID)
		}
		if len(filter.CategoryIDs) > materialCategoryFilterLimit {
			return repository.MaterialFilter{}, errors.New("category_ids 过多")
		}
	}
	for _, enum := range []struct {
		query string
		value *string
		valid map[string]struct{}
	}{
		{"joined", &filter.Joined, map[string]struct{}{"joined": {}, "not_joined": {}}},
		{"my_usage", &filter.MyUsage, map[string]struct{}{"used": {}, "unused": {}}},
		{"team_usage", &filter.TeamUsage, map[string]struct{}{"used": {}, "unused": {}}},
	} {
		raw := strings.TrimSpace(c.Query(enum.query))
		if raw == "" {
			continue
		}
		if _, ok := enum.valid[raw]; !ok {
			return repository.MaterialFilter{}, errors.New(enum.query + " 无效")
		}
		*enum.value = raw
	}

	for _, field := range []struct {
		name   string
		target *int64
	}{{"strategy_id", &filter.StrategyID}, {"operator_id", &filter.OperatorID}} {
		if raw := strings.TrimSpace(c.Query(field.name)); raw != "" {
			value, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || value <= 0 {
				return repository.MaterialFilter{}, errors.New(field.name + " 无效")
			}
			*field.target = value
		}
	}
	for _, field := range []struct {
		name   string
		target *int
	}{{"page", &filter.Page}, {"page_size", &filter.PageSize}} {
		if raw := c.Query(field.name); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil || value < 1 || (field.name == "page_size" && value > 200) {
				return repository.MaterialFilter{}, errors.New(field.name + " 无效")
			}
			*field.target = value
		}
	}
	for _, field := range []struct {
		name   string
		target **time.Time
	}{{"published_from", &filter.PublishedFrom}, {"published_before", &filter.PublishedBefore}} {
		if raw := c.Query(field.name); raw != "" {
			value, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				return repository.MaterialFilter{}, errors.New(field.name + " 无效")
			}
			*field.target = &value
		}
	}
	for _, field := range []struct {
		name   string
		target **int64
	}{{"view_count_min", &filter.ViewCountMin}, {"view_count_max", &filter.ViewCountMax}, {"like_count_min", &filter.LikeCountMin}, {"like_count_max", &filter.LikeCountMax}, {"favorite_count_min", &filter.FavoriteCountMin}, {"favorite_count_max", &filter.FavoriteCountMax}} {
		if raw := c.Query(field.name); raw != "" {
			value, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || value < 0 {
				return repository.MaterialFilter{}, errors.New(field.name + " 无效")
			}
			*field.target = &value
		}
	}
	return filter, nil
}

func parseOptionalCategoryID(raw string) (identityservice.CategoryID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("category_id 无效")
	}
	return identityservice.CategoryID(value), nil
}

func ListMaterials(_ context.Context, c *hertzapp.RequestContext) {
	actor, ok := actor(c)
	if !ok {
		return
	}
	filter, err := parseMaterialListFilter(c)
	if err != nil {
		api.BadRequest(c, 15001, "素材筛选参数无效")
		return
	}
	items, err := productionservice.ListMaterialPage(actor, filter)
	if err != nil {
		writeProductionError(c, err)
		return
	}
	api.Success(c, items)
}

func GetMaterial(_ context.Context, c *hertzapp.RequestContext) {
	actor, ok := actor(c)
	if !ok {
		return
	}
	id, ok := materialID(c)
	if !ok {
		return
	}
	item, err := productionservice.GetMaterial(actor, id)
	if err != nil {
		writeProductionError(c, err)
		return
	}
	api.Success(c, item)
}

func AddMaterialUsage(_ context.Context, c *hertzapp.RequestContext) {
	actor, ok := actor(c)
	if !ok {
		return
	}
	id, ok := materialID(c)
	if !ok {
		return
	}
	var selection productionservice.MaterialSelectorContext
	if len(c.Request.Body()) > 0 {
		if err := json.Unmarshal(c.Request.Body(), &selection); err != nil {
			api.BadRequest(c, 15001, "选材上下文无效")
			return
		}
	}
	var usage model.MaterialUsage
	var created bool
	var err error
	if selection.StrategyID != 0 || selection.OperatorID != 0 {
		usage, created, err = productionservice.AddUsageForSelection(actor, id, selection)
	} else {
		usage, created, err = productionservice.AddUsage(actor, id)
	}
	if err != nil {
		writeProductionError(c, err)
		return
	}
	writeUsageAdded(c, usage, created)
}

// VideoLink is the body of the detail link endpoint; see the Service method
// for why the address is not part of the material body.
type VideoLink struct {
	URL string `json:"url"`
}

func GetMaterialVideoURL(ctx context.Context, c *hertzapp.RequestContext) {
	actor, ok := actor(c)
	if !ok {
		return
	}
	id, ok := materialID(c)
	if !ok {
		return
	}
	url, err := productionservice.VideoURL(ctx, actor, id)
	if err != nil {
		writeProductionError(c, err)
		return
	}
	api.Success(c, VideoLink{URL: url})
}

// CreateMaterialDownload queues a download of a prepared material to the actor's
// own Local Agent, and answers 202 because nothing has been downloaded yet: the
// task is pending until a node claims it, and the client's next honest source of
// progress is `GET /api/v1/file-transfer-tasks`.
func CreateMaterialDownload(ctx context.Context, c *hertzapp.RequestContext) {
	actor, ok := actor(c)
	if !ok {
		return
	}
	id, ok := materialID(c)
	if !ok {
		return
	}
	task, err := productionservice.CreateDownload(ctx, actor, id)
	if err != nil {
		writeProductionError(c, err)
		return
	}
	api.Accepted(c, task)
}

// writeUsageAdded answers 201 for a new or restored relation and 200 for a click
// on one that was already active. The bodies are identical, which is exactly why
// the service has to report the difference: the frontend's `parseResponse`
// returns `data` either way, so nothing downstream can recover the distinction
// from the response.
//
// Split out from the handler so the mapping is reachable from a test: getting
// past `actor(c)` needs a live session row, but the decision itself needs only
// the flag.
func writeUsageAdded(c *hertzapp.RequestContext, usage any, created bool) {
	if !created {
		api.Success(c, usage)
		return
	}
	api.Created(c, usage)
}

func ListMyMaterials(_ context.Context, c *hertzapp.RequestContext) {
	actor, ok := actor(c)
	if !ok {
		return
	}
	filter, err := parseMaterialListFilter(c)
	if err != nil {
		api.BadRequest(c, 15001, "素材筛选参数无效")
		return
	}
	items, err := productionservice.ListMyMaterialPage(actor, filter)
	if err != nil {
		writeProductionError(c, err)
		return
	}
	api.Success(c, items)
}

func RemoveMaterialUsage(_ context.Context, c *hertzapp.RequestContext) {
	actor, ok := actor(c)
	if !ok {
		return
	}
	id, ok := usageID(c)
	if !ok {
		return
	}
	if err := productionservice.RemoveUsage(actor, id); err != nil {
		writeProductionError(c, err)
		return
	}
	// A real 204 with no body, not the 200 `api.NoContent` envelope: this is the
	// one route whose frozen contract says 204, and the frontend's
	// `parseResponse` unwraps a 200 `data:null` into a returned value, so the two
	// are observably different to its caller.
	api.NoContentEmpty(c)
}

func RestoreMaterialUsage(_ context.Context, c *hertzapp.RequestContext) {
	actor, ok := actor(c)
	if !ok {
		return
	}
	id, ok := usageID(c)
	if !ok {
		return
	}
	if err := productionservice.RestoreUsage(actor, id); err != nil {
		writeProductionError(c, err)
		return
	}
	// The removal's answer, for the removal's reason: the frontend's client reads a
	// 204 as "no body" and hands nothing back, so a `data:null` envelope here would
	// be a shape its caller is not written against.
	api.NoContentEmpty(c)
}

func writeProductionError(c *hertzapp.RequestContext, err error) {
	switch {
	case errors.Is(err, productionservice.ErrForbidden):
		api.Forbidden(c, 15002, "没有权限访问该素材")
	case errors.Is(err, productionservice.ErrUsageForbidden):
		api.ForbiddenNamed(c, 15007, "没有权限操作该素材关系", "material_usage_forbidden")
	case errors.Is(err, productionservice.ErrMaterialUnavailable):
		api.ConflictNamed(c, 15005, "素材视频尚未准备好", "material_unavailable")
	case errors.Is(err, productionservice.ErrUsageNotFound):
		api.NotFound(c, 15006, "我的素材中不存在该记录")
	case errors.Is(err, productionservice.ErrNotFound):
		api.NotFound(c, 15003, "素材不存在")
	case errors.Is(err, productionservice.ErrInvalidInput):
		api.BadRequest(c, 15001, "素材参数无效")
	default:
		api.InternalError(c, "素材生产服务内部错误")
	}
}
