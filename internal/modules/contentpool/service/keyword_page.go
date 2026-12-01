package service

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/cloudwego/hertz/pkg/common/hlog"
	douyinclient "github.com/wt-media/wt-media-cloud/internal/infra/client/platforms/douyin"
	"github.com/wt-media/wt-media-cloud/internal/modules/contentpool/dto"
)

var providerLogIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)

type keywordPage struct {
	logID   string
	items   []map[string]any
	scanned int
	cursor  int64
	more    bool
}

func validKeywordFilters(days int, band string) bool {
	return slices.Contains([]int{0, 1, 7, 182}, days) && slices.Contains([]string{"", "0-1", "1-5", "5-10000"}, band)
}

func searchKeywordPage(ctx context.Context, input dto.SearchInput, client manualSearchClient) (page keywordPage, err error) {
	if !validKeywordFilters(input.PublishDays, input.DurationBand) {
		return page, ErrDiscoveryInvalid
	}
	started := time.Now()
	var outer, status int64
	var upstreamMore bool
	var stopReason string
	defer func() {
		hlog.CtxInfof(ctx, "event=discovery_keyword_search path=/dyRank logid=%q stop_reason=%s keyword=%q publish_days=%d duration_band=%q offset=%d cursor=%d provider_result=%d provider_status=%d has_more=%t raw=%d valid=%d duration=%s error=%v",
			page.logID, stopReason, input.Keyword, input.PublishDays, input.DurationBand, input.Offset, page.cursor, outer, status, upstreamMore, page.scanned, len(page.items), time.Since(started), err)
	}()
	payload, err := client.Search(ctx, douyinclient.SearchRequest{
		Keyword: input.Keyword, Count: normalizedSearchLimit(input.Limit), Offset: input.Offset,
		PublishDays: input.PublishDays, DurationBand: input.DurationBand,
	})
	outer = int64Value(payload["result"])
	data, ok := payload["data"].(map[string]any)
	logPB, _ := data["log_pb"].(map[string]any)
	extra, _ := data["extra"].(map[string]any)
	for _, value := range []any{data["logid"], logPB["impr_id"], extra["logid"], payload["logid"]} {
		if id := cleanString(value); providerLogIDPattern.MatchString(id) {
			page.logID = id
			break
		}
	}
	if err != nil {
		return page, err
	}
	if !ok {
		return page, fmt.Errorf("%w: keyword response missing data object", ErrDiscoveryUpstreamUnavailable)
	}
	status = int64Value(data["status_code"])
	page.cursor = int64Value(data["cursor"])
	upstreamMore = boolValue(data["has_more"])
	if status != 0 {
		return page, fmt.Errorf("%w: keyword provider status %d", ErrDiscoveryUpstreamUnavailable, status)
	}
	rows := douyinListValues(data)
	if rows == nil {
		return page, fmt.Errorf("%w: keyword response missing a valid result list", ErrDiscoveryUpstreamUnavailable)
	}
	page.scanned = len(rows)
	seen := make(map[string]bool)
	for _, item := range normalizeDouyinValues(rows) {
		raw, _ := item["raw"].(map[string]any)
		id := cleanString(item["platform_content_id"])
		if seen[id] || !validKeywordVideo(raw, input, started) {
			continue
		}
		seen[id] = true
		page.items = append(page.items, item)
	}
	page.more = upstreamMore && page.cursor > int64(input.Offset)
	switch {
	case upstreamMore && !page.more:
		stopReason = "non_advancing_cursor"
	case !upstreamMore:
		stopReason = "last_page"
	}
	return page, nil
}

func validKeywordVideo(raw map[string]any, input dto.SearchInput, now time.Time) bool {
	if raw["aweme_type"] == nil || int64Value(raw["aweme_type"]) != 0 {
		return false
	}
	if input.PublishDays > 0 {
		published := int64Value(raw["create_time"])
		if published < now.Add(-time.Duration(input.PublishDays)*24*time.Hour).Unix() || published > now.Unix() {
			return false
		}
	}
	video, _ := raw["video"].(map[string]any)
	duration := intValue64(raw["duration"], video["duration"])
	if duration <= 0 {
		return false
	}
	switch input.DurationBand {
	case "0-1":
		return duration < 60000
	case "1-5":
		return duration >= 60000 && duration <= 300000
	case "5-10000":
		return duration > 300000
	default:
		return true
	}
}
