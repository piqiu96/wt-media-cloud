package repository

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/wt-media/wt-media-cloud/internal/config"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	"github.com/wt-media/wt-media-cloud/internal/shared/syncstate"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrNotFound = errors.New("work not found")
var ErrConflict = errors.New("public work identity conflicts")

type Filter struct {
	Actor                          identity.PublicUser
	Page, PageSize                 int
	Search, Platform               string
	WorkStatus, Tag, SortBy        string
	HasPinnedComment               *bool
	CategoryID                     int64
	MediaAccountID                 uint64
	PublishedFrom, PublishedBefore *time.Time
}
type Summary struct {
	All   int64 `json:"all"`
	Today int64 `json:"today"`
}
type Store struct {
	DB                    *gorm.DB
	ResolveProfile        func(*gorm.DB, identity.PublicUser, model.Work, *model.MetricsClaim) (bool, error)
	ResolveAccountProfile func(*gorm.DB, identity.PublicUser, uint64, string) (profileID, bitProfileID, bitMainUserID, platformAccountUID string, ready bool, err error)
	Thresholds            config.WorkConfig
	SyncPolicy            config.SyncPolicyConfig
}

// Insert once, then read under the same caller transaction. A duplicate cannot
// replace the original source, title or timestamps.
func (s Store) Record(v model.Work) (out model.Work, err error) {
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		var e error
		out, e = (Store{DB: tx}).record(v)
		if e != nil || !model.SupportsMetrics(out.Platform) {
			return e
		}
		return queueMetric(tx, out, out.FirstObservedAt)
	})
	return
}

func (s Store) record(v model.Work) (model.Work, error) {
	err := s.DB.Create(&v).Error
	if err == nil {
		return v, nil
	}
	var duplicate *mysql.MySQLError
	if !errors.As(err, &duplicate) || duplicate.Number != 1062 {
		return model.Work{}, err
	}
	var prior model.Work
	if err = s.DB.Where("platform=? AND platform_work_id=?", v.Platform, v.PlatformWorkID).First(&prior).Error; err != nil {
		return prior, err
	}
	if prior.PlatformAccountUID != v.PlatformAccountUID || prior.MediaAccountID != v.MediaAccountID || prior.OperatorID != v.OperatorID || prior.TeamID != v.TeamID || prior.CategoryID != v.CategoryID || prior.CompositeOutputID != v.CompositeOutputID || prior.VideoSHA256 != v.VideoSHA256 || prior.WorkURL != v.WorkURL || !prior.PublishedAt.Equal(v.PublishedAt) {
		return model.Work{}, ErrConflict
	}
	if v.PlatformSubmissionID != "" && prior.PublicationID == v.PublicationID && prior.AttemptID == v.AttemptID {
		if prior.PlatformSubmissionID != "" && prior.PlatformSubmissionID != v.PlatformSubmissionID {
			return model.Work{}, ErrConflict
		}
		if prior.PlatformSubmissionID == "" {
			if err := s.DB.Model(&prior).Update("platform_submission_id", v.PlatformSubmissionID).Error; err != nil {
				return model.Work{}, err
			}
			prior.PlatformSubmissionID = v.PlatformSubmissionID
		}
	}
	return prior, nil
}
func (s Store) query(f Filter) *gorm.DB {
	q := s.DB.Model(&model.Work{})
	a := f.Actor
	if a.Role != identity.RoleAdmin {
		if a.Role == identity.RoleSeniorOperator && a.TeamID != nil {
			q = q.Where("team_id=?", *a.TeamID)
		} else {
			q = q.Where("operator_id=?", a.ID)
		}
		q = q.Where("category_id IN ?", a.CategoryIDs)
	}
	if f.WorkStatus != "" {
		q = q.Where("work.work_status=?", f.WorkStatus)
	}
	if f.Tag != "" {
		q = q.Where("? MEMBER OF (work.tags_json->'$[*].tag')", f.Tag)
	}
	if f.HasPinnedComment != nil {
		q = q.Where("work.has_pinned_comment=?", *f.HasPinnedComment)
	}
	if f.Platform != "" {
		q = q.Where("platform=?", f.Platform)
	}
	if f.CategoryID > 0 {
		q = q.Where("category_id=?", f.CategoryID)
	}
	if f.MediaAccountID > 0 {
		q = q.Where("media_account_id=?", f.MediaAccountID)
	}
	if f.Search != "" {
		escaped := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(f.Search)
		q = q.Where("CAST(id AS CHAR)=? OR title LIKE ? ESCAPE '!'", f.Search, "%"+escaped+"%")
	}
	if f.PublishedFrom != nil {
		q = q.Where("published_at>=?", *f.PublishedFrom)
	}
	if f.PublishedBefore != nil {
		q = q.Where("published_at<?", *f.PublishedBefore)
	}
	return q
}
func (s Store) Get(id uint64) (model.Work, error) {
	var v model.Work
	err := s.DB.Preload("Metrics").First(&v, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrNotFound
	}
	return v, err
}
func (s Store) List(f Filter) ([]model.Work, int64, error) {
	q := s.query(f)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []model.Work{}
	switch f.SortBy {
	case "view":
		q = q.Joins("LEFT JOIN work_metric m ON m.work_id=work.id").Select("work.*").Order("m.view DESC")
	case "like":
		q = q.Joins("LEFT JOIN work_metric m ON m.work_id=work.id").Select("work.*").Order("m.`like` DESC")
	case "delta_view_24h":
		q = q.Joins("LEFT JOIN work_metric m ON m.work_id=work.id").Select("work.*").Order("m.delta_view_24h DESC")
	}
	err := q.Order("work.published_at DESC,work.id DESC").Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Preload("Metrics").Find(&out).Error
	if err != nil || len(out) == 0 {
		return out, total, err
	}
	s.attachMetricsSync(f.Actor, out, time.Now().UTC())
	return out, total, nil
}

func (s Store) attachMetricsSync(a identity.PublicUser, rows []model.Work, now time.Time) {
	if s.DB == nil || len(rows) == 0 {
		return
	}
	policy := s.SyncPolicy.WithDefaults()
	ownedTargets := make([]syncstate.AccountTarget, 0, len(rows))
	allAccountIDs := make([]uint64, 0, len(rows))
	seenAcc := make(map[uint64]bool, len(rows))
	for _, w := range rows {
		if w.MediaAccountID == 0 {
			continue
		}
		if !seenAcc[w.MediaAccountID] {
			seenAcc[w.MediaAccountID] = true
			allAccountIDs = append(allAccountIDs, w.MediaAccountID)
		}
		if w.OperatorID == int64(a.ID) && model.SupportsMetrics(w.Platform) {
			ownedTargets = append(ownedTargets, syncstate.AccountTarget{
				MediaAccountID: w.MediaAccountID,
				OperatorID:     w.OperatorID,
				TeamID:         w.TeamID,
				Platform:       w.Platform,
			})
		}
	}
	if len(ownedTargets) > 0 {
		_, _ = syncstate.TriggerPageEnter(s.DB, ownedTargets, syncstate.KindMetrics, policy.MetricsPageTTL.Duration, now)
	}
	states, err := syncstate.ListByAccountIDs(s.DB, allAccountIDs, syncstate.KindMetrics)
	if err != nil {
		return
	}
	for i := range rows {
		if st, ok := states[rows[i].MediaAccountID]; ok {
			v := st.View()
			rows[i].MetricsSync = &v
		}
	}
}
func (s Store) Summary(f Filter, from, before time.Time) (Summary, error) {
	var v Summary
	q := s.query(f)
	err := q.Select("COUNT(*) AS all_count,COALESCE(SUM(published_at>=? AND published_at<?),0) AS today", from, before).Row().Scan(&v.All, &v.Today)
	return v, err
}
func FileReferenced(tx *gorm.DB, id int64) (bool, error) {
	var n int64
	err := tx.Model(&model.Work{}).Where("cover_file_id=?", id).Count(&n).Error
	return n > 0, err
}

func (s Store) visibleWork(a identity.PublicUser, id uint64, lock bool) (model.Work, error) {
	var w model.Work
	q := s.query(Filter{Actor: a})
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.First(&w, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrNotFound
	}
	return w, err
}

func (s Store) SetTags(a identity.PublicUser, id uint64, tags []model.Tag, now time.Time) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		w, err := (Store{DB: tx}).visibleWork(a, id, true)
		if err != nil {
			return err
		}
		viralChanged := hasViral(w.Tags) != hasViral(tags)
		w.Tags = tags
		if err := tx.Model(&w).Select("Tags").Updates(&w).Error; err != nil {
			return err
		}
		if !viralChanged {
			return nil
		}
		var metric model.Metrics
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&metric, "work_id=?", id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil || metric.Status == "queued" || metric.Status == "refreshing" {
			return err
		}
		_, stopped := collectionSchedule(w, now)
		if metric.AutoCollectStopped == stopped {
			return nil
		}
		return tx.Model(&metric).Updates(map[string]any{"auto_collect_stopped": stopped, "next_attempt_at": now}).Error
	})
}

func hasViral(tags []model.Tag) bool {
	return slices.ContainsFunc(tags, func(tag model.Tag) bool { return tag.Tag == model.TagViral })
}
