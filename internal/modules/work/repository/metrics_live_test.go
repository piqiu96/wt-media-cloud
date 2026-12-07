package repository_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	driver "github.com/go-sql-driver/mysql"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database/migration"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/work/repository"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func metricStore(t *testing.T) repo.Store {
	t.Helper()
	if os.Getenv("WT_MEDIA_TEST_LIVE_DB") != "1" {
		t.Skip("isolated MySQL requires WT_MEDIA_TEST_LIVE_DB=1")
	}
	config.MustInitializeRuntimePaths()
	cfg, e := config.Load()
	if e != nil {
		t.Fatal(e)
	}
	c := cfg.Databases[0]
	d := driver.NewConfig()
	d.User = c.Username
	d.Passwd = c.Password
	d.Net = "tcp"
	d.Addr = fmt.Sprintf("%s:%d", c.Host, c.Port)
	d.ParseTime = true
	d.Loc = time.UTC
	root, e := gorm.Open(gormmysql.Open(d.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal(e)
	}
	name := fmt.Sprintf("wt_metrics_test_%d", time.Now().UnixNano())
	if e = root.Exec("CREATE DATABASE " + name).Error; e != nil {
		t.Fatal(e)
	}
	d.DBName = name
	db, e := gorm.Open(gormmysql.Open(d.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		sql, _ := db.DB()
		sql.Close()
		root.Exec("DROP DATABASE " + name)
		sql, _ = root.DB()
		sql.Close()
	})
	// The exact Work model columns, without unrelated publication foreign keys.
	workSchema, e := os.ReadFile(config.GetRuntimePaths().Migrations + "/20261121_112_public_work.sql")
	if e != nil {
		t.Fatal(e)
	}
	sql := string(workSchema)
	start := strings.Index(sql, "CREATE TABLE work (")
	if start < 0 {
		t.Fatal("work schema missing")
	}
	end := start + strings.Index(sql[start:], ";") + 1
	// Drop fixture-only FKs; indexes/column types remain the actual provider DDL.
	lines := []byte{}
	s := sql[start:end]
	for _, line := range strings.Split(s, "\n") {
		if strings.Contains(line, "CONSTRAINT fk_work_") {
			continue
		}
		lines = append(lines, []byte(line+"\n")...)
	}
	ddl := string(lines)
	ddl = strings.ReplaceAll(ddl, ",\n) ENGINE", "\n) ENGINE")
	if e = db.Exec(ddl).Error; e != nil {
		t.Fatal(e)
	}
	body, e := os.ReadFile(config.GetRuntimePaths().Migrations + "/20261127_119_work_metrics.sql")
	if e != nil {
		t.Fatal(e)
	}
	cover, e := os.ReadFile(config.GetRuntimePaths().Migrations + "/20261129_126_work_platform_cover.sql")
	if e != nil {
		t.Fatal(e)
	}
	decay, e := os.ReadFile(config.GetRuntimePaths().Migrations + "/20261208_133_work_metrics_decay.sql")
	if e != nil {
		t.Fatal(e)
	}
	m := []migration.Migration{{Version: "119", Name: "metrics", SQL: string(body)}, {Version: "126", Name: "platform cover", SQL: string(cover)}}
	if _, e = migration.Apply(context.Background(), db, m); e != nil {
		t.Fatal(e)
	}
	if e = db.Exec(`INSERT INTO work (id, platform, platform_work_id, work_url, platform_account_uid, media_account_id, operator_id, team_id, category_id, publication_id, attempt_id, composite_output_id, title, account_name, cover_resource_path, cover_file_id, video_sha256, published_at, first_observed_at)
	VALUES (999, 'baidu', 'legacy', '', 'old', 1, 99, 7, 1, 999, 999, 999, 'legacy', '', '', 1, '', UTC_TIMESTAMP(6), UTC_TIMESTAMP(6))`).Error; e != nil {
		t.Fatal(e)
	}
	if e = db.Exec(`CREATE TABLE publication_task (
		id BIGINT UNSIGNED PRIMARY KEY, work_id BIGINT UNSIGNED, current_attempt_id BIGINT UNSIGNED,
		platform VARCHAR(32), platform_work_id VARCHAR(255) COLLATE utf8mb4_bin,
		platform_account_uid VARCHAR(255) COLLATE utf8mb4_bin, operator_id BIGINT UNSIGNED,
		team_id BIGINT UNSIGNED, category_id BIGINT UNSIGNED, media_account_id BIGINT UNSIGNED,
		status VARCHAR(24), platform_submission_id VARCHAR(255) COLLATE utf8mb4_bin
	) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`).Error; e != nil {
		t.Fatal(e)
	}
	if e = db.Exec(`INSERT INTO publication_task VALUES (999, 999, 999, 'baidu', 'legacy', 'old', 99, 7, 1, 1, 'published', '1882371730190912814')`).Error; e != nil {
		t.Fatal(e)
	}
	m = append(m, migration.Migration{Version: "133", Name: "work metrics decay", SQL: string(decay)})
	if _, e = migration.Apply(context.Background(), db, m); e != nil {
		t.Fatal(e)
	}
	var prior model.Work
	if e = db.First(&prior, 999).Error; e != nil || prior.PlatformSubmissionID != "1882371730190912814" {
		t.Fatal(prior.PlatformSubmissionID, e)
	}
	var old model.Metrics
	if e = db.First(&old, "work_id=?", 999).Error; e != nil || old.Source != "baidu_creator_backend" || old.Status != "queued" {
		t.Fatal(old, e)
	}
	if applied, e := migration.Apply(context.Background(), db, m); e != nil || len(applied) != 0 {
		t.Fatal("migration replay", e)
	}
	return repo.Store{DB: db}
}
func TestLiveMetricsLifecycleAndLease(t *testing.T) {
	s := metricStore(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	team := identity.TeamID(7)
	a := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	w := model.Work{ID: 1, Platform: "bilibili", PlatformWorkID: "123", PlatformAccountUID: "456", OperatorID: 9, TeamID: 7, CategoryID: 1, PublishedAt: now, FirstObservedAt: now}
	for _, v := range []model.Work{w, func() model.Work { v := w; v.ID = 2; v.PlatformWorkID = "124"; v.OperatorID = 10; return v }(), func() model.Work { v := w; v.ID = 3; v.PlatformWorkID = "125"; v.CategoryID = 2; return v }()} {
		if _, e := s.Record(v); e != nil {
			t.Fatal(e)
		}
	}
	var wg sync.WaitGroup
	claims := make(chan *model.MetricsClaim, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); c, e := s.ClaimMetrics(a, now); claims <- c; errs <- e }()
	}
	wg.Wait()
	close(claims)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var c *model.MetricsClaim
	n := 0
	for v := range claims {
		if v != nil {
			c = v
			n++
		}
	}
	if n != 1 || c.WorkID != 1 {
		t.Fatalf("concurrent/scope claims: %d %+v", n, c)
	}
	if v, e := s.RequestMetrics(1, now.Add(time.Second)); e != nil || v.Status != "refreshing" {
		t.Fatal("in-flight refresh not coalesced", v, e)
	}
	zero := uint64(0)
	seven := uint64(7)
	counts := model.Counts{View: &seven, Like: &zero, Favorite: &zero, Coin: &zero, Reply: &zero, Danmaku: &zero}
	in := model.MetricsReport{LeaseToken: c.LeaseToken, PlatformWorkID: "123", PlatformAccountUID: "456", Counts: &counts}
	if _, e := s.ReportMetrics(10, 1, in, now); !errors.Is(e, repo.ErrMetricsLease) {
		t.Fatal("foreign report", e)
	}
	good, e := s.ReportMetrics(9, 1, in, now.Add(time.Second))
	if e != nil || good.View == nil || *good.View != 7 {
		t.Fatal(good, e)
	}
	if _, e := s.ReportMetrics(9, 1, in, now.Add(2*time.Second)); !errors.Is(e, repo.ErrMetricsLease) {
		t.Fatal("replayed report", e)
	}
	loaded, e := s.Get(1)
	if e != nil || loaded.Metrics == nil || *loaded.Metrics.View != 7 {
		t.Fatal("detail preload", loaded, e)
	}
	rows, _, e := s.List(repo.Filter{Actor: a, Page: 1, PageSize: 20})
	if e != nil || len(rows) != 1 || rows[0].Metrics == nil {
		t.Fatal("list preload", rows, e)
	}
	if v, e := s.ClaimMetrics(a, now.Add(2*time.Second)); e != nil || v != nil {
		t.Fatal("not due claimed", v, e)
	}
	s.RequestMetrics(1, now.Add(3*time.Second))
	c, e = s.ClaimMetrics(a, now.Add(3*time.Second))
	if e != nil || c == nil {
		t.Fatal(c, e)
	}
	in.LeaseToken = c.LeaseToken
	in.Counts = nil
	in.Error = "rate_limited"
	bad, e := s.ReportMetrics(9, 1, in, now.Add(61*time.Second))
	if e != nil || *bad.View != 7 || !bad.CollectedAt.Equal(*good.CollectedAt) || bad.Status != "failed" {
		t.Fatal("failure lost success", bad, e)
	}
	if v, e := s.ClaimMetrics(a, now.Add(2*time.Minute)); e != nil || v != nil {
		t.Fatal("backoff ignored", v, e)
	}
	c, e = s.ClaimMetrics(a, now.Add(7*time.Minute))
	if e != nil || c == nil {
		t.Fatal(c, e)
	}
	old := c.LeaseToken
	c, e = s.ClaimMetrics(a, now.Add(9*time.Minute))
	if e != nil || c == nil || c.LeaseToken == old {
		t.Fatal("expired lease not recovered", c, e)
	}
	in.LeaseToken = old
	if _, e := s.ReportMetrics(9, 1, in, now.Add(9*time.Minute)); !errors.Is(e, repo.ErrMetricsLease) {
		t.Fatal("late report overwrote lease", e)
	}
	var snapshots int64
	s.DB.Model(&model.MetricSnapshot{}).Count(&snapshots)
	if snapshots != 1 {
		t.Fatal("failed/replayed reports made snapshots", snapshots)
	}
}

func TestLiveWorkCoverPersistsAlongsideCloudReference(t *testing.T) {
	s := metricStore(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	const cover = "https://i0.hdslb.com/bfs/archive/verified.jpg"
	w := model.Work{ID: 1, Platform: "bilibili", PlatformWorkID: "123", PlatformCoverURL: cover, CoverFileID: 18, OperatorID: 9, TeamID: 7, CategoryID: 1, PublishedAt: now, FirstObservedAt: now}
	if _, err := s.Record(w); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(w.ID)
	if err != nil || got.PlatformCoverURL != cover || got.CoverFileID != w.CoverFileID {
		t.Fatalf("work cover references changed: %+v %v", got, err)
	}
}

func TestLiveWorkDecayAndAtomicRefresh(t *testing.T) {
	s := metricStore(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	a := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{1}}
	w := model.Work{ID: 1, Platform: "bilibili", PlatformWorkID: "123", PlatformAccountUID: "456", OperatorID: 9, TeamID: 7, CategoryID: 1, PublishedAt: now.Add(-26 * time.Hour), FirstObservedAt: now}
	if _, err := s.Record(w); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RequestBulk(a, []uint64{1, 2}, now.Add(time.Hour)); !errors.Is(err, repo.ErrNotFound) {
		t.Fatal(err)
	}
	c, err := s.ClaimMetrics(a, now)
	if err != nil || c == nil {
		t.Fatal(c, err)
	}
	result, err := s.RequestBulk(a, []uint64{1}, now)
	if err != nil || len(result.QueuedWorkIDs) != 0 || len(result.SkippedWorkIDs) != 1 {
		t.Fatal(result, err)
	}
	zero := uint64(0)
	counts := model.Counts{View: &zero, Like: &zero, Favorite: &zero, Coin: &zero, Reply: &zero, Danmaku: &zero}
	v, err := s.ReportMetrics(9, 1, model.MetricsReport{LeaseToken: c.LeaseToken, PlatformWorkID: "123", PlatformAccountUID: "456", Counts: &counts}, now)
	if err != nil || v.DeltaView24h == nil || *v.DeltaView24h != 0 || !v.NextAttemptAt.Equal(now.Add(6*time.Hour)) {
		t.Fatal(v, err)
	}
	w, err = s.Get(1)
	if err != nil || w.WorkStatus != "suspected_abnormal" {
		t.Fatal(w, err)
	}
	points, err := s.Snapshots(a, 1)
	if err != nil || len(points) != 1 || points[0].DeltaView1h == nil || *points[0].DeltaView1h != 0 {
		t.Fatal(points, err)
	}
}

func TestLiveBaiduMetricsAndWorkProjections(t *testing.T) {
	s := metricStore(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	a := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{1}}
	for _, w := range []model.Work{
		{ID: 1, Platform: "baidu", PlatformWorkID: "123", PlatformSubmissionID: "1882371730190912814", PlatformAccountUID: "456", MediaAccountID: 7, OperatorID: 9, TeamID: 7, CategoryID: 1, PublishedAt: now.Add(-24 * time.Hour), FirstObservedAt: now},
		{ID: 2, Platform: "bilibili", PlatformWorkID: "321", PlatformAccountUID: "456", OperatorID: 9, TeamID: 7, CategoryID: 1, PublishedAt: now, FirstObservedAt: now},
		{ID: 3, Platform: "baidu", PlatformWorkID: "555", PlatformAccountUID: "456", MediaAccountID: 7, OperatorID: 9, TeamID: 7, CategoryID: 1, PublishedAt: now.Add(-8 * 24 * time.Hour), FirstObservedAt: now.Add(-time.Minute)},
		{ID: 4, Platform: "baidu", PlatformWorkID: "666", PlatformSubmissionID: "1111111", PlatformAccountUID: "456", MediaAccountID: 7, OperatorID: 9, TeamID: 7, CategoryID: 1, PublishedAt: now.Add(-8 * 24 * time.Hour), FirstObservedAt: now.Add(-time.Minute)},
	} {
		if _, err := s.Record(w); err != nil {
			t.Fatal(err)
		}
	}
	s.ResolveProfile = func(_ *gorm.DB, user identity.PublicUser, w model.Work, claim *model.MetricsClaim) (bool, error) {
		if user.ID != a.ID || w.MediaAccountID != 7 {
			t.Fatal(user, w)
		}
		if w.ID == 3 {
			t.Fatal("work without submission provenance reached profile resolution")
		}
		claim.MediaAccountID, claim.ProfileID, claim.BitProfileID = "7", "8", "profile-eight"
		if w.ID == 1 {
			claim.BitMainUserID = "bit-main-owner"
		}
		return true, nil
	}
	legacy, err := s.ClaimMetrics(a, now)
	if err != nil || legacy == nil || legacy.WorkID != 2 || legacy.Platform != "bilibili" {
		t.Fatal(legacy, err)
	}
	c, err := s.ClaimMetrics(a, now, "baidu")
	if err != nil || c == nil || c.Platform != "baidu" || c.ProfileID != "8" || c.BitProfileID != "profile-eight" || c.BitMainUserID != "bit-main-owner" || c.PlatformSubmissionID != "1882371730190912814" {
		t.Fatal(c, err)
	}
	for id, want := range map[uint64]string{3: "work_provenance_unavailable", 4: "profile_unavailable"} {
		w, err := s.Get(id)
		if err != nil || w.Metrics == nil || w.Metrics.LastError != want || w.Metrics.LeaseToken != "" {
			t.Fatal(id, w.Metrics, err)
		}
	}
	in := model.MetricsReport{LeaseToken: legacy.LeaseToken, PlatformWorkID: "321", PlatformAccountUID: "456", Counts: &model.Counts{View: new(uint64)}}
	if _, err := s.ReportMetrics(int64(a.ID), 2, in, now); !errors.Is(err, repo.ErrMetricsInvalid) {
		t.Fatal("Bilibili let through partial counts", err)
	}
	views := uint64(2000)
	in = model.MetricsReport{LeaseToken: c.LeaseToken, PlatformWorkID: c.PlatformWorkID, PlatformAccountUID: c.PlatformAccountUID, Counts: &model.Counts{View: &views}}
	got, err := s.ReportMetrics(int64(a.ID), 1, in, now)
	if err != nil || got.Like != nil || got.Source != "baidu_creator_backend" || got.DeltaView24h == nil || *got.DeltaView24h != views {
		t.Fatal(got, err)
	}
	if err := s.SetTags(a, 2, []model.Tag{{Tag: "watch", Source: "manual"}}, now); err != nil {
		t.Fatal(err)
	}
	for _, filter := range []repo.Filter{
		{Tag: "high_potential", SortBy: "delta_view_24h"},
		{Tag: "watch", SortBy: "like"},
		{SortBy: "view"},
	} {
		filter.Actor, filter.Page, filter.PageSize = a, 1, 20
		rows, total, err := s.List(filter)
		if err != nil || len(rows) == 0 || total != int64(len(rows)) {
			t.Fatal(filter, rows, total, err)
		}
		if filter.Tag == "watch" {
			if rows[0].ID != 2 || rows[0].Tags[0].Source != "manual" {
				t.Fatal(rows)
			}
		} else if rows[0].ID != 1 || rows[0].Tags[0].Source != "auto" {
			t.Fatal(rows)
		}
	}
	// 离线后的采集以当前时间为起点，并在寿命结束后仅允许手动唤醒。
	later := now.Add(8 * 24 * time.Hour)
	c, err = s.ClaimMetrics(a, later, "baidu")
	if err != nil || c == nil {
		t.Fatal(c, err)
	}
	views += 7
	in.LeaseToken = c.LeaseToken
	got, err = s.ReportMetrics(int64(a.ID), 1, in, later)
	if err != nil || !got.AutoCollectStopped || got.DeltaView24h == nil || *got.DeltaView24h != 7 {
		t.Fatal(got, err)
	}
	if c, err = s.ClaimMetrics(a, later, "baidu"); err != nil || c != nil {
		t.Fatal(c, err)
	}
	if _, err := s.RequestBulk(a, []uint64{1}, later); err != nil {
		t.Fatal(err)
	}
	c, err = s.ClaimMetrics(a, later, "baidu")
	if err != nil || c == nil {
		t.Fatal(c, err)
	}
	in.LeaseToken, in.Counts, in.Error = c.LeaseToken, nil, "unavailable"
	if _, err := s.ReportMetrics(int64(a.ID), 1, in, later); err != nil {
		t.Fatal(err)
	}
	if w, err := s.Get(1); err != nil || w.WorkStatus != "normal" {
		t.Fatal(w, err)
	}
	if _, err := s.RequestBulk(a, []uint64{1}, later); err != nil {
		t.Fatal(err)
	}
	c, err = s.ClaimMetrics(a, later, "baidu")
	if err != nil || c == nil {
		t.Fatal(c, err)
	}
	in.LeaseToken, in.Counts, in.Error = c.LeaseToken, nil, "work_deleted"
	got, err = s.ReportMetrics(int64(a.ID), 1, in, later)
	if err != nil || !got.AutoCollectStopped || got.View == nil || *got.View != views {
		t.Fatal(got, err)
	}
	w, err := s.Get(1)
	if err != nil || w.WorkStatus != "unavailable" {
		t.Fatal(w, err)
	}
	if c, err = s.ClaimMetrics(a, later.Add(time.Hour), "baidu"); err != nil || c != nil {
		t.Fatal(c, err)
	}
	foreign := a
	foreign.ID++
	if err := s.SetTags(foreign, 1, []model.Tag{}, now); !errors.Is(err, repo.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := s.Snapshots(foreign, 1); !errors.Is(err, repo.ErrNotFound) {
		t.Fatal(err)
	}
	if err := s.SetTags(a, 1, []model.Tag{}, now); err != nil {
		t.Fatal(err)
	}
	if w, err := s.Get(1); err != nil || w.Tags == nil || len(w.Tags) > 0 {
		t.Fatal(w, err)
	}
}
