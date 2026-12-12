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
	"github.com/wt-media/wt-media-cloud/internal/shared/syncstate"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrMetricsLease    = errors.New("work metrics lease lost")
	ErrMetricsInvalid  = errors.New("invalid work metrics")
	ErrMetricsPaused   = errors.New("account metrics paused by risk control")
	ErrMetricsCooldown = errors.New("metrics refresh in cooldown")
)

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

// ResolveDirectMetrics 校验单作品同步直拉资格（权限、未熔断、1分钟冷却、Profile 就绪）。
func (s Store) ResolveDirectMetrics(a identity.PublicUser, id uint64, now time.Time) (syncstate.DirectRequest, error) {
	var req syncstate.DirectRequest
	policy := s.SyncPolicy.WithDefaults()
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		w, err := (Store{DB: tx}).visibleWork(a, id, true)
		if err != nil {
			return err
		}
		if w.OperatorID != int64(a.ID) || !model.SupportsMetrics(w.Platform) {
			return ErrMetricsInvalid
		}
		if paused, _, err := syncstate.IsAccountPaused(tx, w.MediaAccountID); err != nil {
			return err
		} else if paused {
			return ErrMetricsPaused
		}
		var m model.Metrics
		if err := tx.Where("work_id=?", w.ID).First(&m).Error; err == nil {
			if m.CollectedAt != nil && now.Sub(*m.CollectedAt) < policy.MetricsSingleCooldown.Duration {
				return ErrMetricsCooldown
			}
		}
		if s.ResolveProfile == nil {
			return errors.New("work metrics profile resolver is missing")
		}
		claim := model.MetricsClaim{
			WorkID:               w.ID,
			Platform:             w.Platform,
			PlatformWorkID:       w.PlatformWorkID,
			PlatformSubmissionID: w.PlatformSubmissionID,
			PlatformAccountUID:   w.PlatformAccountUID,
		}
		ready, err := s.ResolveProfile(tx, a, w, &claim)
		if err != nil {
			return err
		}
		if !ready || claim.BitProfileID == "" || claim.BitMainUserID == "" {
			return errors.New("profile_unavailable")
		}
		req = syncstate.DirectRequest{
			Kind:                 syncstate.KindMetrics,
			OperatorID:           int64(a.ID),
			WorkID:               w.ID,
			Platform:             w.Platform,
			PlatformWorkID:       w.PlatformWorkID,
			PlatformSubmissionID: w.PlatformSubmissionID,
			PlatformAccountUID:   w.PlatformAccountUID,
			MediaAccountID:       w.MediaAccountID,
			BitProfileID:         claim.BitProfileID,
			BitMainUserID:        claim.BitMainUserID,
			WorkURL:              w.WorkURL,
		}
		return nil
	})
	return req, err
}

// RequestBulk 将选中的作品按账号去重合并进 account_sync_state（Cloud 硬执行 5 分钟冷却与风控暂停拦截）。
func (s Store) RequestBulk(a identity.PublicUser, ids []uint64, now time.Time) (out model.RefreshResult, err error) {
	out = model.RefreshResult{
		QueuedWorkIDs:      []string{},
		SkippedWorkIDs:     []string{},
		QueuedAccountIDs:   []string{},
		CooldownAccountIDs: []string{},
		PausedAccountIDs:   []string{},
	}
	policy := s.SyncPolicy.WithDefaults()
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	compactIDs := slices.Compact(sorted)

	works := make([]model.Work, 0, len(compactIDs))
	targets := make([]syncstate.AccountTarget, 0, len(compactIDs))
	workIDsByAcc := make(map[uint64][]uint64)

	err = s.DB.Transaction(func(tx *gorm.DB) error {
		for _, id := range compactIDs {
			w, err := (Store{DB: tx}).visibleWork(a, id, true)
			if err != nil {
				return err
			}
			if !model.SupportsMetrics(w.Platform) {
				return ErrMetricsInvalid
			}
			works = append(works, w)
			targets = append(targets, syncstate.AccountTarget{
				MediaAccountID: w.MediaAccountID,
				OperatorID:     w.OperatorID,
				TeamID:         w.TeamID,
				Platform:       w.Platform,
			})
			workIDsByAcc[w.MediaAccountID] = append(workIDsByAcc[w.MediaAccountID], w.ID)
		}
		return nil
	})
	if err != nil {
		return model.RefreshResult{}, err
	}

	summary, err := syncstate.TriggerManual(s.DB, targets, syncstate.KindMetrics, policy.MetricsManualCooldown.Duration, workIDsByAcc, now)
	if err != nil {
		return model.RefreshResult{}, err
	}
	queuedAccSet := make(map[uint64]bool, len(summary.QueuedAccountIDs))
	for _, accID := range summary.QueuedAccountIDs {
		queuedAccSet[accID] = true
		out.QueuedAccountIDs = append(out.QueuedAccountIDs, strconv.FormatUint(accID, 10))
	}
	for _, accID := range summary.CooldownAccountIDs {
		out.CooldownAccountIDs = append(out.CooldownAccountIDs, strconv.FormatUint(accID, 10))
	}
	for _, accID := range summary.PausedAccountIDs {
		out.PausedAccountIDs = append(out.PausedAccountIDs, strconv.FormatUint(accID, 10))
	}

	// 将已入队账号下的选中作品标记为 queued，供列表行内即时显示「同步中…」。
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		for _, w := range works {
			if !queuedAccSet[w.MediaAccountID] {
				out.SkippedWorkIDs = append(out.SkippedWorkIDs, strconv.FormatUint(w.ID, 10))
				continue
			}
			_, _, e := refreshMetric(tx, w, now)
			if e != nil {
				return e
			}
			out.QueuedWorkIDs = append(out.QueuedWorkIDs, strconv.FormatUint(w.ID, 10))
		}
		return nil
	})
	if err != nil {
		return model.RefreshResult{}, err
	}
	return out, nil
}

// ClaimAccountMetrics 优先领取单作品同步直拉请求，其次按账号领取 account_sync_state（含 6h±1h 后台保底）。
func (s Store) ClaimAccountMetrics(a identity.PublicUser, now time.Time, platforms ...string) (*model.AccountMetricsClaim, error) {
	if len(platforms) == 0 {
		platforms = []string{model.PlatformBilibili, model.PlatformBaidu}
	}
	if direct := syncstate.DefaultDirectBroker().Poll(int64(a.ID), syncstate.KindMetrics, platforms); direct != nil {
		return &model.AccountMetricsClaim{
			Mode:                 "direct_work",
			MediaAccountID:       direct.MediaAccountID,
			Platform:             direct.Platform,
			PlatformAccountUID:   direct.PlatformAccountUID,
			BitProfileID:         direct.BitProfileID,
			BitMainUserID:        direct.BitMainUserID,
			LeaseToken:           direct.Token,
			WorkID:               direct.WorkID,
			PlatformWorkID:       direct.PlatformWorkID,
			PlatformSubmissionID: direct.PlatformSubmissionID,
		}, nil
	}
	for range 10 {
		state, requestedIDs, err := syncstate.ClaimAccount(s.DB, int64(a.ID), syncstate.KindMetrics, platforms, true, 120*time.Second, now)
		if err != nil || state == nil {
			return nil, err
		}
		if s.ResolveAccountProfile == nil {
			return nil, errors.New("account metrics profile resolver is missing")
		}
		profileID, bitProfileID, bitMainUserID, platformUID, ready, err := s.ResolveAccountProfile(s.DB, a, state.MediaAccountID, state.Platform)
		if err != nil {
			return nil, err
		}
		if !ready || bitProfileID == "" || bitMainUserID == "" {
			retryAt := now.Add(30 * time.Minute)
			_ = syncstate.FailAccount(s.DB, state.MediaAccountID, syncstate.KindMetrics, *state.LeaseToken, "profile_unavailable", "账号浏览器窗口或绑定暂不可用", &retryAt, now)
			continue
		}
		var recentWorks []model.Work
		if err := s.DB.Where("operator_id=? AND media_account_id=? AND platform=? AND work_status<>?",
			a.ID, state.MediaAccountID, state.Platform, model.StatusUnavailable).
			Order("published_at DESC, id DESC").Limit(100).Find(&recentWorks).Error; err != nil {
			return nil, err
		}
		// 补充选中但不在最近 100 条内的旧作品引用，供 Agent 补拉。
		known := make(map[uint64]bool, len(recentWorks))
		for _, w := range recentWorks {
			known[w.ID] = true
		}
		var missingReq []uint64
		for _, reqID := range requestedIDs {
			if !known[reqID] {
				missingReq = append(missingReq, reqID)
			}
		}
		if len(missingReq) > 0 {
			var extra []model.Work
			if err := s.DB.Where("operator_id=? AND media_account_id=? AND id IN ?", a.ID, state.MediaAccountID, missingReq).Find(&extra).Error; err == nil {
				recentWorks = append(recentWorks, extra...)
			}
		}
		refs := make([]model.AccountWorkRef, 0, len(recentWorks))
		for _, w := range recentWorks {
			refs = append(refs, model.AccountWorkRef{
				WorkID:               w.ID,
				PlatformWorkID:       w.PlatformWorkID,
				PlatformSubmissionID: w.PlatformSubmissionID,
				Title:                w.Title,
			})
		}
		reqStrs := make([]string, 0, len(requestedIDs))
		for _, reqID := range requestedIDs {
			reqStrs = append(reqStrs, strconv.FormatUint(reqID, 10))
		}
		return &model.AccountMetricsClaim{
			Mode:               "account_page",
			MediaAccountID:     state.MediaAccountID,
			Platform:           state.Platform,
			PlatformAccountUID: platformUID,
			ProfileID:          profileID,
			BitProfileID:       bitProfileID,
			BitMainUserID:      bitMainUserID,
			LeaseToken:         *state.LeaseToken,
			Works:              refs,
			RequestedWorkIDs:   reqStrs,
		}, nil
	}
	return nil, nil
}

// ReportAccountMetrics 批量写入账号整页指标（含选定旧作品补拉），设置 6h±1h 后台保底或触发风控熔断。
func (s Store) ReportAccountMetrics(user int64, mediaAccountID uint64, in model.AccountMetricsReport, now time.Time) error {
	policy := s.SyncPolicy.WithDefaults()
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var state syncstate.AccountSyncState
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("media_account_id=? AND sync_kind=? AND operator_id=?", mediaAccountID, syncstate.KindMetrics, user).
			Take(&state).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrMetricsLease
			}
			return err
		}
		if state.LeaseToken == nil || *state.LeaseToken != in.LeaseToken {
			return ErrMetricsLease
		}
		if in.Error != "" {
			retryAt := now.Add(time.Minute * time.Duration(10<<min(state.Failures, 4)))
			return syncstate.FailAccount(tx, mediaAccountID, syncstate.KindMetrics, in.LeaseToken, in.Error, in.ErrorMessage, &retryAt, now)
		}
		for _, item := range in.Items {
			w, err := lockWork(tx, item.WorkID)
			if err != nil {
				if errors.Is(err, ErrNotFound) {
					continue
				}
				return err
			}
			if w.OperatorID != user || w.MediaAccountID != mediaAccountID || w.PlatformWorkID != item.PlatformWorkID {
				continue
			}
			var v model.Metrics
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&v, "work_id=?", w.ID).Error; errors.Is(err, gorm.ErrRecordNotFound) {
				v = model.Metrics{WorkID: w.ID, Source: model.MetricsSource(w.Platform), NextAttemptAt: now}
			} else if err != nil {
				return err
			}
			v.Source = model.MetricsSource(w.Platform)
			if item.Error == "" && item.Counts != nil && item.Counts.Valid(w.Platform) {
				if err := s.collect(tx, &w, &v, *item.Counts, now); err != nil {
					return err
				}
			} else if item.Error != "" {
				failMetric(w, &v, item.Error, now)
				if item.Error == "work_deleted" {
					w.WorkStatus = model.StatusUnavailable
					if err := tx.Model(&w).Update("work_status", w.WorkStatus).Error; err != nil {
						return err
					}
				}
			}
			if err := tx.Save(&v).Error; err != nil {
				return err
			}
		}
		nextDue := syncstate.JitteredBackgroundNext(policy.MetricsBackgroundMin.Duration, policy.MetricsBackgroundMax.Duration, now)
		return syncstate.CompleteAccount(tx, mediaAccountID, syncstate.KindMetrics, in.LeaseToken, &nextDue, now)
	})
}

func (s Store) ClaimMetrics(a identity.PublicUser, now time.Time, platforms ...string) (*model.MetricsClaim, error) {
	if len(platforms) == 0 {
		platforms = []string{model.PlatformBilibili}
	}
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
				v = model.Metrics{WorkID: w.ID, Source: model.MetricsSource(w.Platform), NextAttemptAt: now}
			} else if e != nil {
				return e
			}
			claim := model.MetricsClaim{WorkID: w.ID, Platform: w.Platform, PlatformWorkID: w.PlatformWorkID, PlatformAccountUID: w.PlatformAccountUID, PlatformSubmissionID: w.PlatformSubmissionID}
			// B 站与百家号统一绑定账号 Profile 代理，杜绝 B 站指标泄露本机 IP。
			if w.Platform == model.PlatformBaidu && w.PlatformSubmissionID == "" {
				deferred = true
				v.LastAttemptAt = &now
				failMetric(w, &v, "work_provenance_unavailable", now)
				return tx.Save(&v).Error
			}
			if s.ResolveProfile != nil {
				ready, e := s.ResolveProfile(tx, a, w, &claim)
				if e != nil {
					return e
				}
				if w.Platform == model.PlatformBaidu && (!ready || claim.MediaAccountID == "" || claim.ProfileID == "" || claim.BitProfileID == "" || claim.BitMainUserID == "") {
					deferred = true
					v.LastAttemptAt = &now
					failMetric(w, &v, "profile_unavailable", now)
					return tx.Save(&v).Error
				}
			} else if w.Platform == model.PlatformBaidu {
				return errors.New("work metrics profile resolver is missing")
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
	isDirect := syncstate.DefaultDirectBroker().Has(in.LeaseToken)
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
			if !isDirect {
				return ErrMetricsLease
			}
			v = model.Metrics{WorkID: w.ID, Source: model.MetricsSource(w.Platform), NextAttemptAt: now}
		} else if e != nil {
			return e
		}
		if !isDirect && (v.LeaseToken != in.LeaseToken || v.LeaseUntil == nil || !v.LeaseUntil.After(now)) {
			return ErrMetricsLease
		}
		if in.Error == "" && (in.Counts == nil || !in.Counts.Valid(w.Platform)) {
			return ErrMetricsInvalid
		}
		v.Source = model.MetricsSource(w.Platform)
		status := w.WorkStatus
		if in.Error == "" {
			if e = s.collect(tx, &w, &v, *in.Counts, now); e != nil {
				return e
			}
		} else {
			failMetric(w, &v, in.Error, now)
			if in.Error == "work_deleted" {
				w.WorkStatus = model.StatusUnavailable
			}
			if syncstate.IsRiskError(in.Error, "") {
				_ = syncstate.PauseAccount(tx, syncstate.AccountTarget{
					MediaAccountID: w.MediaAccountID,
					OperatorID:     w.OperatorID,
					TeamID:         w.TeamID,
					Platform:       w.Platform,
				}, in.Error, "获取作品指标触发风控或登录失效，已暂停同步与发稿", now)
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
	if isDirect {
		if err != nil {
			syncstate.DefaultDirectBroker().Complete(in.LeaseToken, nil, err)
		} else if in.Error != "" {
			syncstate.DefaultDirectBroker().Complete(in.LeaseToken, out, errors.New(in.Error))
		} else {
			syncstate.DefaultDirectBroker().Complete(in.LeaseToken, out, nil)
		}
	}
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
