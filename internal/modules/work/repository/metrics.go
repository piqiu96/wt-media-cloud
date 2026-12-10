package repository

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"time"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrMetricsLease = errors.New("work metrics lease lost")
var ErrMetricsInvalid = errors.New("invalid work metrics")

func queueMetric(tx *gorm.DB, w model.Work, now time.Time) error {
	v := model.Metrics{WorkID: w.ID, Status: "queued", Source: model.MetricsSource(w.Platform), NextAttemptAt: now}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&v).Error
}

func lockWork(tx *gorm.DB, id uint64) (model.Work, error) {
	var w model.Work
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&w, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrNotFound
	}
	return w, err
}

func refreshMetric(tx *gorm.DB, w model.Work, now time.Time) (v model.Metrics, queued bool, err error) {
	if !model.SupportsMetrics(w.Platform) {
		return v, false, ErrMetricsInvalid
	}
	if err := queueMetric(tx, w, now); err != nil {
		return v, false, err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&v, "work_id=?", w.ID).Error; err != nil {
		return v, false, err
	}
	if v.LeaseUntil != nil && v.LeaseUntil.After(now) {
		return v, false, nil
	}
	v.Status = "queued"
	v.NextAttemptAt = now
	v.LeaseToken = ""
	v.LeaseUntil = nil
	return v, true, tx.Save(&v).Error
}

func (s Store) RequestMetrics(id uint64, now time.Time) (out model.Metrics, err error) {
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		w, e := lockWork(tx, id)
		if e != nil {
			return e
		}
		out, _, e = refreshMetric(tx, w, now)
		return e
	})
	return
}

func (s Store) RequestBulk(a identity.PublicUser, ids []uint64, now time.Time) (out model.RefreshResult, err error) {
	out = model.RefreshResult{QueuedWorkIDs: []string{}, SkippedWorkIDs: []string{}}
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		for _, id := range slices.Compact(sorted) {
			w, err := (Store{DB: tx}).visibleWork(a, id, true)
			if err != nil {
				return err
			}
			_, queued, err := refreshMetric(tx, w, now)
			if err != nil {
				return err
			}
			if queued {
				out.QueuedWorkIDs = append(out.QueuedWorkIDs, strconv.FormatUint(id, 10))
			} else {
				out.SkippedWorkIDs = append(out.SkippedWorkIDs, strconv.FormatUint(id, 10))
			}
		}
		return nil
	})
	if err != nil {
		return model.RefreshResult{}, err
	}
	return
}

func (s Store) ClaimMetrics(a identity.PublicUser, now time.Time, platforms ...string) (*model.MetricsClaim, error) {
	if len(platforms) == 0 {
		platforms = []string{model.PlatformBilibili}
	}
	// 不可用的百度绑定独立退避，避免阻挡同一负责人的其他到期作品。
	for range 10 {
		var out *model.MetricsClaim
		var deferred bool
		err := s.DB.Transaction(func(tx *gorm.DB) error {
			var w model.Work
			q := (Store{DB: tx}).query(Filter{Actor: a}).
				Joins("LEFT JOIN work_metric m ON m.work_id=work.id").
				Where("work.operator_id=? AND work.platform IN ?", a.ID, platforms).
				Where("(m.work_id IS NULL OR m.next_attempt_at<=?) AND (m.lease_until IS NULL OR m.lease_until<=?)", now, now).
				Where("(m.work_id IS NULL OR m.auto_collect_stopped=0 OR m.status IN ('queued','refreshing'))").
				Select("work.*").Order("COALESCE(m.next_attempt_at,work.first_observed_at),work.id").
				Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "work"}, Options: "SKIP LOCKED"})
			if e := q.Take(&w).Error; errors.Is(e, gorm.ErrRecordNotFound) {
				return nil
			} else if e != nil {
				return e
			}
			var v model.Metrics
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&v, "work_id=?", w.ID).Error; errors.Is(e, gorm.ErrRecordNotFound) {
				// 滚动升级期间旧版 Cloud 仍可能写入没有指标行的作品。
				v = model.Metrics{WorkID: w.ID, Source: model.MetricsSource(w.Platform), NextAttemptAt: now}
			} else if e != nil {
				return e
			}
			claim := model.MetricsClaim{WorkID: w.ID, Platform: w.Platform, PlatformWorkID: w.PlatformWorkID, PlatformAccountUID: w.PlatformAccountUID}
			if w.Platform == model.PlatformBaidu {
				if w.PlatformSubmissionID == "" {
					deferred = true
					v.LastAttemptAt = &now
					failMetric(w, &v, "work_provenance_unavailable", now)
					return tx.Save(&v).Error
				}
				claim.PlatformSubmissionID = w.PlatformSubmissionID
				if s.ResolveProfile == nil {
					return errors.New("work metrics profile resolver is missing")
				}
				ready, e := s.ResolveProfile(tx, a, w, &claim)
				if e != nil {
					return e
				}
				if !ready || claim.MediaAccountID == "" || claim.ProfileID == "" || claim.BitProfileID == "" || claim.BitMainUserID == "" {
					deferred = true
					v.LastAttemptAt = &now
					failMetric(w, &v, "profile_unavailable", now)
					return tx.Save(&v).Error
				}
			}
			key := make([]byte, 32)
			if _, e := rand.Read(key); e != nil {
				return e
			}
			until := now.Add(90 * time.Second)
			v.LeaseToken = hex.EncodeToString(key)
			v.LeaseUntil = &until
			v.LastAttemptAt = &now
			v.Status = "refreshing"
			if e := tx.Save(&v).Error; e != nil {
				return e
			}
			claim.LeaseToken = v.LeaseToken
			out = &claim
			return nil
		})
		if err != nil || !deferred {
			return out, err
		}
	}
	return nil, nil
}

func (s Store) ReportMetrics(user int64, id uint64, in model.MetricsReport, now time.Time) (out model.Metrics, err error) {
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		w, e := lockWork(tx, id)
		if e != nil {
			return e
		}
		if w.OperatorID != user || !model.SupportsMetrics(w.Platform) || w.PlatformWorkID != in.PlatformWorkID || w.PlatformAccountUID != in.PlatformAccountUID {
			return ErrMetricsLease
		}
		var v model.Metrics
		if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&v, "work_id=?", id).Error; errors.Is(e, gorm.ErrRecordNotFound) {
			return ErrMetricsLease
		} else if e != nil {
			return e
		}
		if v.LeaseToken != in.LeaseToken || v.LeaseUntil == nil || !v.LeaseUntil.After(now) {
			return ErrMetricsLease
		}
		if in.Error == "" && (in.Counts == nil || !in.Counts.Valid(w.Platform)) {
			return ErrMetricsInvalid
		}
		status := w.WorkStatus
		if in.Error == "" {
			if e = s.collect(tx, &w, &v, *in.Counts, now); e != nil {
				return e
			}
		} else {
			failMetric(w, &v, in.Error, now)
			// 旧 Agent 也用 unavailable 表示网络故障，不能据此判定作品下架。
			if in.Error == "work_deleted" {
				w.WorkStatus = model.StatusUnavailable
			}
		}
		if status != w.WorkStatus {
			if e = tx.Model(&w).Update("work_status", w.WorkStatus).Error; e != nil {
				return e
			}
		}
		if e = tx.Save(&v).Error; e != nil {
			return e
		}
		out = v
		return nil
	})
	return
}

func (s Store) collect(tx *gorm.DB, w *model.Work, v *model.Metrics, counts model.Counts, now time.Time) error {
	snapshot := model.MetricSnapshot{WorkID: w.ID, Counts: counts, CollectedAt: now}
	if err := tx.Create(&snapshot).Error; err != nil {
		return err
	}
	var point model.TrendPoint
	query := `SELECT ` + trendColumns() + ` FROM work_metric_snapshot point JOIN work w ON w.id=point.work_id WHERE point.id=?`
	if err := tx.Raw(query, snapshot.ID).Scan(&point).Error; err != nil {
		return err
	}
	v.Counts = counts
	v.ViewDeltas = point.ViewDeltas
	v.CollectedAt = &now
	v.Status = "ready"
	v.LastError = ""
	v.LeaseToken = ""
	v.LeaseUntil = nil
	v.Failures = 0
	w.WorkStatus = model.StatusNormal
	if now.Sub(w.PublishedAt) >= 24*time.Hour && *counts.View == 0 {
		w.WorkStatus = model.StatusSuspectedAbnormal
	}
	previousTags := len(w.Tags)
	s.applyAutoTags(w, v.ViewDeltas)
	if len(w.Tags) != previousTags {
		if err := tx.Model(w).Select("Tags").Updates(w).Error; err != nil {
			return err
		}
	}
	v.NextAttemptAt, v.AutoCollectStopped = collectionSchedule(*w, now)
	return nil
}
