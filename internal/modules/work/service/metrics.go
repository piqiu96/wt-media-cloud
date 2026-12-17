package service

import (
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	accounts "github.com/wt-media/wt-media-cloud/internal/modules/mediaaccount/service"
	profiles "github.com/wt-media/wt-media-cloud/internal/modules/profilebinding/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/repository"
	"github.com/wt-media/wt-media-cloud/internal/shared/syncstate"
	"gorm.io/gorm"
)

var (
	ErrMetricsPaused   = repository.ErrMetricsPaused
	ErrMetricsCooldown = repository.ErrMetricsCooldown
	ErrDirectTimeout   = syncstate.ErrDirectTimeout
)

type MetricsRepository interface {
	RequestMetrics(uint64, time.Time) (model.Metrics, error)
	RequestBulk(identity.PublicUser, []uint64, time.Time) (model.RefreshResult, error)
	ClaimMetrics(identity.PublicUser, time.Time, ...string) (*model.MetricsClaim, error)
	ReportMetrics(int64, uint64, model.MetricsReport, time.Time) (model.Metrics, error)
}

type AccountMetricsRepository interface {
	ResolveDirectMetrics(identity.PublicUser, uint64, time.Time) (syncstate.DirectRequest, error)
	ClaimAccountMetrics(identity.PublicUser, time.Time, ...string) (*model.AccountMetricsClaim, error)
	ReportAccountMetrics(int64, uint64, model.AccountMetricsReport, time.Time) error
}

type MetricsService struct {
	Works *Service
	Repo  MetricsRepository
}

func WiredMetrics() *MetricsService {
	cfg := config.Get()
	return &MetricsService{
		Works: Wired(),
		Repo: repository.Store{
			DB:                    database.DB(),
			ResolveProfile:        resolveMetricsProfile,
			ResolveAccountProfile: resolveAccountMetricsProfile,
			Thresholds:            cfg.Work,
			SyncPolicy:            cfg.SConf.SyncPolicy,
		},
	}
}

func resolveMetricsProfile(tx *gorm.DB, a identity.PublicUser, w model.Work, claim *model.MetricsClaim) (bool, error) {
	id := strconv.FormatUint(w.MediaAccountID, 10)
	account, err := accounts.GetOwnedAccountRecord(a, id, tx)
	if errors.Is(err, accounts.ErrForbidden) || errors.Is(err, accounts.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if account.TeamID == nil || int64(*account.TeamID) != w.TeamID || !account.Enabled || string(account.Platform) != w.Platform || account.PlatformAccountID != w.PlatformAccountUID || account.BrowserProfileID == "" || !slices.Contains(account.CategoryIDs, identity.CategoryID(w.CategoryID)) {
		return false, nil
	}
	profile, found, err := profiles.GetProfileInScope(account.BrowserProfileID, tx)
	if err != nil {
		return false, err
	}
	if !found || profile.UserID != a.ID || !profile.Enabled || profile.LocalState != profiles.ProfileActive || profile.ReservedProxyID != "" || profile.CookieOperationID != "" || profile.BitProfileID == "" || profile.BitMainUserID == "" {
		return false, nil
	}
	claim.MediaAccountID = id
	claim.ProfileID = account.BrowserProfileID
	claim.BitProfileID = profile.BitProfileID
	claim.BitMainUserID = profile.BitMainUserID
	return true, nil
}

func resolveAccountMetricsProfile(tx *gorm.DB, a identity.PublicUser, mediaAccountID uint64, plat string) (string, string, string, string, bool, error) {
	id := strconv.FormatUint(mediaAccountID, 10)
	account, err := accounts.GetOwnedAccountRecord(a, id, tx)
	if errors.Is(err, accounts.ErrForbidden) || errors.Is(err, accounts.ErrNotFound) {
		return "", "", "", "", false, nil
	}
	if err != nil {
		return "", "", "", "", false, err
	}
	if !account.Enabled || string(account.Platform) != plat || account.BrowserProfileID == "" || account.PlatformAccountID == "" {
		return "", "", "", "", false, nil
	}
	profile, found, err := profiles.GetProfileInScope(account.BrowserProfileID, tx)
	if err != nil {
		return "", "", "", "", false, err
	}
	if !found || profile.UserID != a.ID || !profile.Enabled || profile.LocalState != profiles.ProfileActive || profile.ReservedProxyID != "" || profile.CookieOperationID != "" || profile.BitProfileID == "" || profile.BitMainUserID == "" {
		return "", "", "", "", false, nil
	}
	return account.BrowserProfileID, profile.BitProfileID, profile.BitMainUserID, account.PlatformAccountID, true, nil
}

func (s *MetricsService) Request(a identity.PublicUser, id uint64, now time.Time) (model.Metrics, error) {
	w, err := s.Works.Repo.Get(id)
	if err != nil {
		return model.Metrics{}, err
	}
	if !CanRead(a, w) {
		return model.Metrics{}, ErrNotFound
	}
	if !model.SupportsMetrics(w.Platform) {
		return model.Metrics{}, ErrInvalid
	}
	return s.Repo.RequestMetrics(id, now)
}

// RequestDirect 单作品详情手动点击刷新：直接走同步直拉（不写异步队列），等待本地 Agent 即时返回。
func (s *MetricsService) RequestDirect(ctx context.Context, a identity.PublicUser, id uint64, now time.Time) (model.Metrics, error) {
	accRepo, ok := s.Repo.(AccountMetricsRepository)
	if !ok {
		return s.Request(a, id, now)
	}
	req, err := accRepo.ResolveDirectMetrics(a, id, now)
	if err != nil {
		return model.Metrics{}, err
	}
	res, err := syncstate.DefaultDirectBroker().EnqueueAndWait(ctx, req, 18*time.Second)
	if err != nil {
		if m, ok := res.(model.Metrics); ok && m.WorkID != 0 {
			return m, err
		}
		return model.Metrics{}, err
	}
	if m, ok := res.(model.Metrics); ok {
		return m, nil
	}
	return model.Metrics{}, ErrInvalid
}

func (s *MetricsService) RequestBulk(a identity.PublicUser, ids []uint64, now time.Time) (model.RefreshResult, error) {
	if err := validateActor(a); err != nil {
		return model.RefreshResult{}, err
	}
	if len(ids) == 0 || len(ids) > 100 || slices.Contains(ids, 0) {
		return model.RefreshResult{}, ErrInvalid
	}
	return s.Repo.RequestBulk(a, ids, now)
}

func (s *MetricsService) Claim(a identity.PublicUser, now time.Time, platforms []string) (*model.MetricsClaim, error) {
	if err := validateClaimPlatforms(a, platforms); err != nil {
		return nil, err
	}
	if platforms != nil && len(platforms) == 0 {
		return nil, nil
	}
	return s.Repo.ClaimMetrics(a, now, platforms...)
}

func (s *MetricsService) ClaimAccount(a identity.PublicUser, now time.Time, platforms []string) (*model.AccountMetricsClaim, error) {
	if err := validateClaimPlatforms(a, platforms); err != nil {
		return nil, err
	}
	if platforms != nil && len(platforms) == 0 {
		return nil, nil
	}
	accRepo, ok := s.Repo.(AccountMetricsRepository)
	if !ok {
		return nil, ErrInvalid
	}
	return accRepo.ClaimAccountMetrics(a, now, platforms...)
}

func validateClaimPlatforms(a identity.PublicUser, platforms []string) error {
	if err := validateActor(a); err != nil {
		return err
	}
	if len(platforms) > 2 {
		return ErrInvalid
	}
	for _, platform := range platforms {
		if !model.SupportsMetrics(platform) {
			return ErrInvalid
		}
	}
	if len(platforms) == 2 && platforms[0] == platforms[1] {
		return ErrInvalid
	}
	return nil
}

func (s *MetricsService) Report(user int64, id uint64, in model.MetricsReport, now time.Time) (model.Metrics, error) {
	key, err := hex.DecodeString(in.LeaseToken)
	validError := slices.Contains([]string{"unavailable", "work_deleted", "rate_limited", "identity_mismatch", "invalid_response", "profile_unavailable", "auth_expired", "risk_control", "account_banned"}, in.Error)
	if user <= 0 || id == 0 || err != nil || len(key) != 32 || in.PlatformWorkID == "" || len(in.PlatformWorkID) > 255 || in.PlatformAccountUID == "" || len(in.PlatformAccountUID) > 255 || (in.Error == "" && (in.Counts == nil || !in.Counts.Valid(model.PlatformBaidu))) || (in.Error != "" && (!validError || in.Counts != nil)) {
		return model.Metrics{}, ErrInvalid
	}
	return s.Repo.ReportMetrics(user, id, in, now)
}

func (s *MetricsService) ReportAccount(user int64, mediaAccountID uint64, in model.AccountMetricsReport, now time.Time) error {
	key, err := hex.DecodeString(in.LeaseToken)
	if user <= 0 || mediaAccountID == 0 || err != nil || len(key) != 32 || len(in.Items) > 200 {
		return ErrInvalid
	}
	accRepo, ok := s.Repo.(AccountMetricsRepository)
	if !ok {
		return ErrInvalid
	}
	return accRepo.ReportAccountMetrics(user, mediaAccountID, in, now)
}
