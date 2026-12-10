package repository

import (
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
)

func TestCollectionScheduleByPublicationAge(t *testing.T) {
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name           string
		age, delay     time.Duration
		viral, stopped bool
	}{
		{"first hours", 0, 30 * time.Minute, false, false},
		{"three hours", 3 * time.Hour, time.Hour, false, false},
		{"six hours", 6 * time.Hour, 3 * time.Hour, false, false},
		{"next day", 24 * time.Hour, 6 * time.Hour, false, false},
		{"three days", 72 * time.Hour, 24 * time.Hour, false, false},
		{"one week", 7 * 24 * time.Hour, 0, false, true},
		{"viral extension", 7 * 24 * time.Hour, 24 * time.Hour, true, false},
		{"viral cutoff", 14 * 24 * time.Hour, 0, true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := model.Work{PublishedAt: now.Add(-c.age)}
			if c.viral {
				w.Tags = []model.Tag{{Tag: model.TagViral, Source: model.TagSourceManual}}
			}
			next, stopped := collectionSchedule(w, now)
			if !next.Equal(now.Add(c.delay)) || stopped != c.stopped {
				t.Fatalf("next=%v stopped=%v", next, stopped)
			}
		})
	}
}
