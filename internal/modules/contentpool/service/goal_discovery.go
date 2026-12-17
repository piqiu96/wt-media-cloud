package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/cloudwego/hertz/pkg/common/hlog"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/modules/contentpool/dto"
	"github.com/wt-media/wt-media-cloud/internal/modules/contentpool/model"
)

const (
	goalSearchBudget = 20
	goalTargetLimit  = 300
)

type discoveryPlan struct {
	Target       int      `json:"target"`
	Keywords     []string `json:"keywords"`
	PublishDays  int      `json:"publish_days"`
	DurationBand string   `json:"duration_band"`
	MinLikes     int64    `json:"min_likes"`
	MinFavorites int64    `json:"min_favorites"`
	MinComments  int64    `json:"min_comments"`
	MinShares    int64    `json:"min_shares"`
	Author       string   `json:"author"`
	Exclude      []string `json:"exclude_terms"`
	Preference   string   `json:"preference"`
}

const discoveryPlanSchema = `严格按下列 JSON 对象结构返回，字段类型与示例一致：
{"target":30,"keywords":["类目名版本更新","类目名白嫖福利"],"publish_days":0,"duration_band":"","min_likes":0,"min_favorites":0,"min_comments":0,"min_shares":0,"author":"","exclude_terms":[],"preference":""}
target 是 1 到 300 的整数，未指定则为 30。keywords 是 6 到 8 个 4-9 字抖音真实高频搜索短词（严禁书面长句或把“适合做短素材/高点赞/视频”等内部需求词拼进搜索词，不编造输入未提及的具体赛季号）。
publish_days 是整数，只能是 0、1、7 或 182。duration_band 只能是空字符串、"0-1"、"1-5" 或 "5-10000"。
min_likes、min_favorites、min_comments、min_shares 仅在目标明确要求数值时填写非负整数。
author 是一个字符串，填写明确指定的作者昵称或 ID。exclude_terms 是字符串数组，仅包括明确可在标题中匹配的排除词。preference 是一个概括内容偏好的字符串。
用短搜索词表达题材和偏好。未提到的筛选条件按示例留空或填 0。`

const discoverySupplementSchema = `只返回 JSON 对象 {"keywords":["4-9字抖音高频短词"]}，返回 6-8 个不同切入维度的词（最多 8 个）。结合新增缺口切换到尚未搜过的新方向，避免重复已搜词，严禁书面长句。`

func (s *discoveryService) executeGoal(ctx context.Context, task model.CrawlTask) error {
	searcher, ok := s.crawler.(interface {
		searchPage(context.Context, dto.SearchInput) (keywordPage, error)
	})
	if !ok {
		return s.failClaimedTask(task, ErrCrawlerUnavailable)
	}
	prompt := config.Get().AIPrompt.ClawContent.Plan.Prompt
	contextFacts := map[string]any{"platform": task.Platform, "category_id": task.Snapshot["category_id"], "category_name": task.Snapshot["category_name"]}
	basis := map[string]any{"context": contextFacts, "goal": task.Snapshot["goal"], "task_id": task.ID}
	var strategyID int64
	if task.StrategyID != nil {
		strategyID = *task.StrategyID
	}
	var plan discoveryPlan
	if err := discoveryJSON(ctx, "crawl_plan", prompt, discoveryPlanSchema, basis, &plan, task.ID, strategyID); err != nil {
		return s.failClaimedTask(task, err)
	}
	if plan.Target < 1 || plan.Target > goalTargetLimit || !validKeywordFilters(plan.PublishDays, plan.DurationBand) ||
		plan.MinLikes < 0 || plan.MinFavorites < 0 || plan.MinComments < 0 || plan.MinShares < 0 {
		hlog.CtxWarnf(ctx, "event=discovery_ai_invalid_output task_key=crawl_plan task_id=%d strategy_id=%d reason=invalid_target_or_filters", task.ID, strategyID)
		return s.failClaimedTask(task, errors.New("crawl_plan returned invalid target or filters"))
	}
	task.Snapshot["execution_plan"] = plan
	seen := make(map[string]bool)
	remainingPages := goalSearchBudget
	used := []string{}
	keywords := newKeywords(plan.Keywords, nil, 8)
	stopReason := "keywords_exhausted"
	for round := 0; round < 2 && len(keywords) > 0 && remainingPages > 0 && task.Stats.Added < plan.Target; round++ {
		for _, keyword := range keywords {
			if remainingPages == 0 || task.Stats.Added >= plan.Target || ctx.Err() != nil {
				break
			}
			used = append(used, keyword)
			input := dto.SearchInput{Platform: task.Platform, Keyword: keyword, PublishDays: plan.PublishDays, DurationBand: plan.DurationBand}
			for remainingPages > 0 && task.Stats.Added < plan.Target && ctx.Err() == nil {
				remainingPages--
				page, err := searcher.searchPage(ctx, input)
				if err != nil {
					task.Stats.Failed++
					task.Results = append(task.Results, map[string]any{"failure_key": keyword, "offset": input.Offset, "publish_days": input.PublishDays, "duration_band": input.DurationBand, "logid": page.logID, "operation": "keyword", "processing_status": "failed", "failure_reason": err.Error()})
					hlog.CtxWarnf(ctx, "event=discovery_task_search_failed task_id=%d strategy_id=%d keyword=%q offset=%d logid=%q error=%v", task.ID, strategyID, keyword, input.Offset, page.logID, err)
					break
				}
				task.Stats.Scanned += page.scanned
				for _, item := range page.items {
					if task.Stats.Added >= plan.Target {
						break
					}
					id := cleanString(item["platform_content_id"])
					if seen[id] || !plan.accepts(item) {
						continue
					}
					seen[id] = true
					task.Stats.Found++
					s.projectDiscoveredItem(&task, item, "strategy")
					task.Results = append(task.Results, item)
				}
				hlog.CtxInfof(ctx, "event=discovery_task_page task_id=%d strategy_id=%d keyword=%q offset=%d cursor=%d logid=%q raw=%d valid=%d added=%d duplicate=%d failed=%d", task.ID, strategyID, keyword, input.Offset, page.cursor, page.logID, page.scanned, len(page.items), task.Stats.Added, task.Stats.Duplicate, task.Stats.Failed)
				if !page.more {
					break
				}
				input.Offset = int(page.cursor)
			}
		}
		if round > 0 || remainingPages == 0 || task.Stats.Added >= plan.Target || ctx.Err() != nil {
			break
		}
		basis["used_keywords"] = used
		basis["remaining_target"] = plan.Target - task.Stats.Added
		var supplemental struct {
			Keywords []string `json:"keywords"`
		}
		if err := discoveryJSON(ctx, "crawl_plan", prompt, discoverySupplementSchema, basis, &supplemental, task.ID, strategyID); err != nil {
			stopReason = "supplement_failed"
			task.Error = err.Error()
			task.Stats.Failed++
			break
		}
		keywords = newKeywords(supplemental.Keywords, used, 8)
	}
	switch {
	case task.Stats.Added >= plan.Target:
		stopReason = "target_reached"
	case ctx.Err() != nil:
		stopReason = "execution_interrupted"
		task.Error = ctx.Err().Error()
		task.Stats.Failed++
	case remainingPages == 0:
		stopReason = "search_budget_exhausted"
	}
	task.Snapshot["goal_result"] = map[string]any{"target": plan.Target, "added": task.Stats.Added, "shortfall": plan.Target - task.Stats.Added, "stop_reason": stopReason, "used_keywords": used}
	task.Status = crawlStatusFromStats(task.Stats, nil)
	if task.Status == model.CrawlSuccess && task.Stats.Added < plan.Target {
		task.Status = model.CrawlPartialSuccess
	}
	now := s.now()
	task.FinishedAt, task.UpdatedAt = &now, now
	hlog.CtxInfof(ctx, "event=discovery_task_finished task_id=%d strategy_id=%d target=%d added=%d failed=%d stop_reason=%s", task.ID, strategyID, plan.Target, task.Stats.Added, task.Stats.Failed, stopReason)
	_, err := s.store.UpdateCrawlTask(task)
	return err
}

func (plan discoveryPlan) accepts(item map[string]any) bool {
	if int64Value(item["like_count"]) < plan.MinLikes || int64Value(item["favorite_count"]) < plan.MinFavorites ||
		int64Value(item["comment_count"]) < plan.MinComments || int64Value(item["share_count"]) < plan.MinShares {
		return false
	}
	if plan.Author != "" && !strings.EqualFold(plan.Author, cleanString(item["author_name"])) &&
		plan.Author != cleanString(item["author_id"]) && plan.Author != cleanString(item["author_sec_uid"]) {
		return false
	}
	text := strings.ToLower(fmt.Sprintf("%s %s", cleanString(item["title"]), cleanString(item["description"])))
	for _, term := range plan.Exclude {
		if term = strings.ToLower(strings.TrimSpace(term)); term != "" && strings.Contains(text, term) {
			return false
		}
	}
	return true
}

func goalRetryShortfall(snapshot map[string]any) int {
	result, _ := snapshot["goal_result"].(map[string]any)
	return intValue(result["shortfall"], 0)
}

func (s *discoveryService) retryGoalPage(ctx context.Context, task *model.CrawlTask, failure map[string]any, keyword string) (dto.CrawlerResult, error) {
	var result dto.CrawlerResult
	searcher, ok := s.crawler.(interface {
		searchPage(context.Context, dto.SearchInput) (keywordPage, error)
	})
	if !ok {
		return result, ErrCrawlerUnavailable
	}
	raw, err := json.Marshal(task.Snapshot["execution_plan"])
	var plan discoveryPlan
	if err != nil || json.Unmarshal(raw, &plan) != nil || plan.Target < 1 {
		return result, errors.New("invalid goal execution plan in task snapshot")
	}
	input := dto.SearchInput{Platform: task.Platform, Keyword: keyword, Offset: intValue(failure["offset"], 0),
		PublishDays: plan.PublishDays, DurationBand: plan.DurationBand}
	page, err := searcher.searchPage(ctx, input)
	failure["logid"] = page.logID
	var parentID int64
	if task.ParentTaskID != nil {
		parentID = *task.ParentTaskID
	}
	hlog.CtxInfof(ctx, "event=discovery_task_retry_page task_id=%d parent_task_id=%d keyword=%q offset=%d cursor=%d logid=%q error=%v", task.ID, parentID, keyword, input.Offset, page.cursor, page.logID, err)
	for _, item := range page.items {
		if plan.accepts(item) {
			result.Items = append(result.Items, item)
		}
	}
	result.Scanned = page.scanned
	return result, err
}
