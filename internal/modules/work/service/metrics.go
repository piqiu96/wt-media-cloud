package service

import (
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
	"gorm.io/gorm"
)

type MetricsRepository interface {
	RequestMetrics(uint64, time.Time) (model.Metrics, error)
	RequestBulk(identity.PublicUser, []uint64, time.Time) (model.RefreshResult, error)
	ClaimMetrics(identity.PublicUser, time.Time, ...string) (*model.MetricsClaim, error)
	ReportMetrics(int64, uint64, model.MetricsReport, time.Time) (model.Metrics, error)
}

type MetricsService struct {
	Works *Service
	Repo  MetricsRepository
}

func WiredMetrics() *MetricsService {
	return &MetricsService{Works: Wired(), Repo: repository.Store{DB: database.DB(), ResolveProfile: resolveMetricsProfile, Thresholds: config.Get().Work}}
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
	if err := validateActor(a); err != nil {
		return nil, err
	}
	if platforms != nil && len(platforms) == 0 {
		return nil, nil
	}
	if len(platforms) > 2 {
		return nil, ErrInvalid
	}
	for _, platform := range platforms {
		if !model.SupportsMetrics(platform) {
			return nil, ErrInvalid
		}
	}
	if len(platforms) == 2 && platforms[0] == platforms[1] {
		return nil, ErrInvalid
	}
	return s.Repo.ClaimMetrics(a, now, platforms...)
}

func (s *MetricsService) Report(user int64, id uint64, in model.MetricsReport, now time.Time) (model.Metrics, error) {
	key, err := hex.DecodeString(in.LeaseToken)
	validError := slices.Contains([]string{"unavailable", "work_deleted", "rate_limited", "identity_mismatch", "invalid_response", "profile_unavailable"}, in.Error)
	if user <= 0 || id == 0 || err != nil || len(key) != 32 || in.PlatformWorkID == "" || len(in.PlatformWorkID) > 255 || in.PlatformAccountUID == "" || len(in.PlatformAccountUID) > 255 || (in.Error == "" && (in.Counts == nil || !in.Counts.Valid(model.PlatformBaidu))) || (in.Error != "" && (!validError || in.Counts != nil)) {
		return model.Metrics{}, ErrInvalid
	}
	return s.Repo.ReportMetrics(user, id, in, now)
}
