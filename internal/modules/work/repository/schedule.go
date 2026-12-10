package repository

import (
	"slices"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
)

func collectionSchedule(w model.Work, now time.Time) (time.Time, bool) {
	age := now.Sub(w.PublishedAt)
	switch {
	case age < 3*time.Hour:
		return now.Add(30 * time.Minute), false
	case age < 6*time.Hour:
		return now.Add(time.Hour), false
	case age < 24*time.Hour:
		return now.Add(3 * time.Hour), false
	case age < 72*time.Hour:
		return now.Add(6 * time.Hour), false
	case age < 7*24*time.Hour || age < 14*24*time.Hour && hasViral(w.Tags):
		return now.Add(24 * time.Hour), false
	default:
		return now, true
	}
}

func failMetric(w model.Work, v *model.Metrics, reason string, now time.Time) {
	v.Status = "failed"
	v.LastError = reason
	v.LeaseToken = ""
	v.LeaseUntil = nil
	v.Failures = min(v.Failures+1, 5)
	delay := min(5*time.Minute<<(v.Failures-1), time.Hour)
	v.NextAttemptAt = now.Add(delay)
	_, v.AutoCollectStopped = collectionSchedule(w, now)
}

func (s Store) applyAutoTags(w *model.Work, v model.ViewDeltas) {
	var thresholds config.WorkMetricThresholds
	switch w.Platform {
	case model.PlatformBaidu:
		thresholds = s.Thresholds.Baidu
	case model.PlatformBilibili:
		thresholds = s.Thresholds.Bilibili
	default:
		return
	}
	thresholds = thresholds.WithDefaults()
	for _, rule := range []struct {
		tag     string
		h6, h24 uint64
	}{
		{model.TagHighPotential, *thresholds.HighPotentialView6h, *thresholds.HighPotentialView24h},
		{model.TagViral, *thresholds.ViralView6h, *thresholds.ViralView24h},
	} {
		if !thresholdReached(v.DeltaView6h, rule.h6) && !thresholdReached(v.DeltaView24h, rule.h24) {
			continue
		}
		if !slices.ContainsFunc(w.Tags, func(tag model.Tag) bool { return tag.Tag == rule.tag }) {
			w.Tags = append(w.Tags, model.Tag{Tag: rule.tag, Source: model.TagSourceAuto})
		}
	}
}

func thresholdReached(count *uint64, threshold uint64) bool {
	return threshold != 0 && count != nil && *count >= threshold
}
