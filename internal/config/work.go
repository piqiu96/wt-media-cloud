package config

import (
	"fmt"

	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
)

type WorkConfig struct {
	Bilibili WorkMetricThresholds `toml:"bilibili"`
	Baidu    WorkMetricThresholds `toml:"baidu"`
}

type WorkMetricThresholds struct {
	HighPotentialView6h  *uint64 `toml:"high_potential_view_6h"`
	HighPotentialView24h *uint64 `toml:"high_potential_view_24h"`
	ViralView6h          *uint64 `toml:"viral_view_6h"`
	ViralView24h         *uint64 `toml:"viral_view_24h"`
}

func (c WorkMetricThresholds) WithDefaults() WorkMetricThresholds {
	for _, v := range []struct {
		value    **uint64
		fallback uint64
	}{
		{&c.HighPotentialView6h, 1000}, {&c.HighPotentialView24h, 5000},
		{&c.ViralView6h, 10000}, {&c.ViralView24h, 50000},
	} {
		if *v.value == nil {
			*v.value = &v.fallback
		}
	}
	return c
}

func (c WorkConfig) validate() error {
	for _, item := range []struct {
		name       string
		thresholds WorkMetricThresholds
	}{{platform.Bilibili, c.Bilibili}, {platform.Baidu, c.Baidu}} {
		v := item.thresholds.WithDefaults()
		if thresholdConflict(*v.HighPotentialView6h, *v.ViralView6h) || thresholdConflict(*v.HighPotentialView24h, *v.ViralView24h) {
			return fmt.Errorf("work/metrics.toml: %s thresholds must be safe integers and viral must be at least high potential", item.name)
		}
	}
	return nil
}

func thresholdConflict(high, viral uint64) bool {
	// IEEE-754 Number.MAX_SAFE_INTEGER (2^53 - 1).
	const maxSafeInteger = 1<<53 - 1
	return high > maxSafeInteger || viral > maxSafeInteger || high != 0 && viral != 0 && high > viral
}

func (c WorkMetricThresholds) clone() WorkMetricThresholds {
	for _, value := range []**uint64{&c.HighPotentialView6h, &c.HighPotentialView24h, &c.ViralView6h, &c.ViralView24h} {
		if *value != nil {
			copied := **value
			*value = &copied
		}
	}
	return c
}
