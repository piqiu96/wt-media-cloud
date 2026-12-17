package config

import (
	"errors"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
)

type SConf struct {
	BitBrowser           BitBrowserConfig           `toml:"bitbrowser"`
	PublicationBatch     PublicationBatchConfig     `toml:"publication_batch"`
	PublicationExecution PublicationExecutionConfig `toml:"publication_execution"`
	Interaction          InteractionConfig          `toml:"interaction"`
	SyncPolicy           SyncPolicyConfig           `toml:"sync_policy"`
	PublishPolicy        PublishPolicyConfig        `toml:"publish_policy"`
}

type InteractionConfig struct {
	EnabledPlatforms []string `toml:"enabled_platforms"`
}

// SyncPolicyConfig 统一控制作品指标与评论的 TTL、手动冷却与后台保底打散区间。
type SyncPolicyConfig struct {
	MetricsPageTTL         Duration `toml:"metrics_page_ttl"`
	MetricsManualCooldown  Duration `toml:"metrics_manual_cooldown"`
	MetricsSingleCooldown  Duration `toml:"metrics_single_cooldown"`
	MetricsBackgroundMin   Duration `toml:"metrics_background_min"`
	MetricsBackgroundMax   Duration `toml:"metrics_background_max"`
	CommentsPageTTL        Duration `toml:"comments_page_ttl"`
	CommentsManualCooldown Duration `toml:"comments_manual_cooldown"`
	CommentsSingleCooldown Duration `toml:"comments_single_cooldown"`
}

func (c SyncPolicyConfig) WithDefaults() SyncPolicyConfig {
	if c.MetricsPageTTL.Duration == 0 {
		c.MetricsPageTTL.Duration = time.Hour
	}
	if c.MetricsManualCooldown.Duration == 0 {
		c.MetricsManualCooldown.Duration = 5 * time.Minute
	}
	if c.MetricsSingleCooldown.Duration == 0 {
		c.MetricsSingleCooldown.Duration = time.Minute
	}
	if c.MetricsBackgroundMin.Duration == 0 {
		c.MetricsBackgroundMin.Duration = 5 * time.Hour
	}
	if c.MetricsBackgroundMax.Duration == 0 {
		c.MetricsBackgroundMax.Duration = 7 * time.Hour
	}
	if c.CommentsPageTTL.Duration == 0 {
		c.CommentsPageTTL.Duration = 15 * time.Minute
	}
	if c.CommentsManualCooldown.Duration == 0 {
		c.CommentsManualCooldown.Duration = 3 * time.Minute
	}
	if c.CommentsSingleCooldown.Duration == 0 {
		c.CommentsSingleCooldown.Duration = time.Minute
	}
	return c
}

// PublishPolicyConfig 控制各平台默认发稿方式、单账号发稿间隔与每日上限。
type PublishPolicyConfig struct {
	BilibiliDefaultMethod   string   `toml:"bilibili_default_method"`
	BaiduDefaultMethod      string   `toml:"baidu_default_method"`
	BilibiliAccountInterval Duration `toml:"bilibili_account_interval"`
	BilibiliIntervalJitter  Duration `toml:"bilibili_interval_jitter"`
	BaiduAccountInterval    Duration `toml:"baidu_account_interval"`
	BaiduIntervalJitter     Duration `toml:"baidu_interval_jitter"`
	DailyLimitPerAccount    *int     `toml:"daily_limit_per_account"`
}

func (c PublishPolicyConfig) WithDefaults() PublishPolicyConfig {
	if c.BilibiliDefaultMethod == "" {
		c.BilibiliDefaultMethod = "direct_api"
	}
	if c.BaiduDefaultMethod == "" {
		c.BaiduDefaultMethod = "browser_ui"
	}
	if c.BilibiliAccountInterval.Duration == 0 {
		c.BilibiliAccountInterval.Duration = 20 * time.Minute
	}
	if c.BilibiliIntervalJitter.Duration == 0 {
		c.BilibiliIntervalJitter.Duration = 5 * time.Minute
	}
	if c.BaiduAccountInterval.Duration == 0 {
		c.BaiduAccountInterval.Duration = 15 * time.Minute
	}
	if c.BaiduIntervalJitter.Duration == 0 {
		c.BaiduIntervalJitter.Duration = 5 * time.Minute
	}
	if c.DailyLimitPerAccount == nil {
		limit := 5
		c.DailyLimitPerAccount = &limit
	}
	return c
}

func (c PublishPolicyConfig) DefaultMethod(p string) string {
	d := c.WithDefaults()
	switch p {
	case platform.Bilibili:
		return d.BilibiliDefaultMethod
	case platform.Baidu:
		return d.BaiduDefaultMethod
	default:
		return "browser_ui"
	}
}

func (c PublishPolicyConfig) AccountInterval(p string) (base, jitter time.Duration) {
	d := c.WithDefaults()
	switch p {
	case platform.Bilibili:
		return d.BilibiliAccountInterval.Duration, d.BilibiliIntervalJitter.Duration
	case platform.Baidu:
		return d.BaiduAccountInterval.Duration, d.BaiduIntervalJitter.Duration
	default:
		return 15 * time.Minute, 5 * time.Minute
	}
}

func (c PublishPolicyConfig) DailyLimit() int {
	d := c.WithDefaults()
	if d.DailyLimitPerAccount == nil {
		return 5
	}
	return *d.DailyLimitPerAccount
}

func validPublishMethod(method string) bool {
	return method == "" || method == "direct_api" || method == "browser_ui"
}

func (c SConf) Validate() error {
	limits := c.PublicationBatch
	seen := map[string]bool{}
	for _, p := range c.Interaction.EnabledPlatforms {
		if !platform.IsPublishable(p) || seen[p] {
			return errors.New("sconf/sconf.toml: invalid interaction enabled platform")
		}
		seen[p] = true
	}
	sp := c.SyncPolicy
	pp := c.PublishPolicy
	switch {
	case c.BitBrowser.ObservationFreshFor.Duration < 0:
		return errors.New("sconf/sconf.toml: bitbrowser.observation_fresh_for must not be negative")
	case limits.MaxCandidates < 0 || limits.MaxCandidates > 10000:
		return errors.New("sconf/sconf.toml: publication_batch.max_candidates out of range")
	case limits.MaxConcurrency < 0 || limits.MaxConcurrency > 10000:
		return errors.New("sconf/sconf.toml: publication_batch.max_concurrency out of range")
	case limits.MaxGroupIntervalSeconds < 0 || int64(limits.MaxGroupIntervalSeconds) > 4294967295:
		return errors.New("sconf/sconf.toml: publication_batch.max_group_interval_seconds out of range")
	case sp.MetricsPageTTL.Duration < 0 || sp.MetricsManualCooldown.Duration < 0 || sp.MetricsSingleCooldown.Duration < 0 ||
		sp.MetricsBackgroundMin.Duration < 0 || sp.MetricsBackgroundMax.Duration < 0 ||
		sp.CommentsPageTTL.Duration < 0 || sp.CommentsManualCooldown.Duration < 0 || sp.CommentsSingleCooldown.Duration < 0:
		return errors.New("sconf/sconf.toml: sync_policy durations must not be negative")
	case sp.MetricsBackgroundMin.Duration > 0 && sp.MetricsBackgroundMax.Duration > 0 && sp.MetricsBackgroundMin.Duration > sp.MetricsBackgroundMax.Duration:
		return errors.New("sconf/sconf.toml: sync_policy.metrics_background_min must not exceed max")
	case !validPublishMethod(pp.BilibiliDefaultMethod) || !validPublishMethod(pp.BaiduDefaultMethod):
		return errors.New("sconf/sconf.toml: publish_policy default method must be direct_api or browser_ui")
	case pp.BilibiliAccountInterval.Duration < 0 || pp.BilibiliIntervalJitter.Duration < 0 ||
		pp.BaiduAccountInterval.Duration < 0 || pp.BaiduIntervalJitter.Duration < 0:
		return errors.New("sconf/sconf.toml: publish_policy intervals must not be negative")
	case pp.DailyLimitPerAccount != nil && *pp.DailyLimitPerAccount < 0:
		return errors.New("sconf/sconf.toml: publish_policy.daily_limit_per_account must not be negative")
	default:
		return nil
	}
}
