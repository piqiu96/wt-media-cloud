package service

import (
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/repository"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
	"gorm.io/gorm"
)

var ErrInvalid = repository.ErrMetricsInvalid
var ErrNotFound = repository.ErrNotFound
var ErrConflict = repository.ErrConflict

type Filter = repository.Filter
type Summary = repository.Summary
type Repository interface {
	Get(uint64) (model.Work, error)
	List(Filter) ([]model.Work, int64, error)
	Summary(Filter, time.Time, time.Time) (Summary, error)
	Snapshots(identity.PublicUser, uint64) ([]model.TrendPoint, error)
	SetTags(identity.PublicUser, uint64, []model.Tag, time.Time) error
}
type Service struct{ Repo Repository }

func Wired() *Service {
	return &Service{Repo: repository.Store{DB: database.DB(), SyncPolicy: config.Get().SConf.SyncPolicy}}
}
func CanRead(a identity.PublicUser, v model.Work) bool {
	t := identity.TeamID(v.TeamID)
	return a.ID > 0 && a.Status == identity.UserStatusEnabled && a.CanAccess(identity.UserID(v.OperatorID), &t, identity.CategoryID(v.CategoryID))
}
func (s *Service) Get(a identity.PublicUser, id uint64) (model.Work, error) {
	v, err := s.Repo.Get(id)
	if err == nil && !CanRead(a, v) {
		return model.Work{}, ErrNotFound
	}
	if err == nil {
		err = refreshCoverPath(&v)
	}
	return v, err
}

func refreshCoverPath(v *model.Work) error {
	if v.CoverFileID <= 0 {
		return nil
	}
	f, err := files.ReadSavedReference(database.DB(), v.CoverFileID)
	if errors.Is(err, files.ErrNotFound) {
		v.CoverResourcePath = ""
		v.CoverThumbnailURL = ""
		return nil
	}
	if err != nil {
		return err
	}
	v.CoverResourcePath = files.AccessPath(f)
	v.CoverThumbnailURL = files.ThumbnailURL(f)
	return nil
}
func validateActor(a identity.PublicUser) error {
	if a.ID <= 0 || a.Status != identity.UserStatusEnabled || a.Role != identity.RoleAdmin && a.Role != identity.RoleSeniorOperator && a.Role != identity.RoleOperator || a.Role == identity.RoleSeniorOperator && a.TeamID == nil {
		return ErrNotFound
	}
	return nil
}

func validate(a identity.PublicUser, f Filter) error {
	if err := validateActor(a); err != nil {
		return err
	}
	if f.Page < 1 || f.PageSize < 1 || f.PageSize > 100 || f.CategoryID < 0 || utf8.RuneCountInString(f.Search) > 100 || f.Platform != "" && !platform.IsPublishable(f.Platform) && f.Platform != platform.Xiaohongshu || f.PublishedFrom != nil && f.PublishedBefore != nil && !f.PublishedFrom.Before(*f.PublishedBefore) {
		return ErrInvalid
	}
	if !slices.Contains([]string{"", model.StatusNormal, model.StatusSuspectedAbnormal, model.StatusUnavailable}, f.WorkStatus) || f.Tag != "" && !validTag(f.Tag) || !slices.Contains([]string{"", "published_at", "view", "like", "delta_view_24h"}, f.SortBy) {
		return ErrInvalid
	}
	return nil
}

func validTag(tag string) bool {
	return tag == model.TagViral || tag == model.TagHighPotential || tag == model.TagWatch
}

func (s *Service) Snapshots(a identity.PublicUser, id uint64) ([]model.TrendPoint, error) {
	if err := validateActor(a); err != nil {
		return nil, err
	}
	return s.Repo.Snapshots(a, id)
}

func (s *Service) SetTags(a identity.PublicUser, id uint64, tags []string, now time.Time) (model.Work, error) {
	if err := validateActor(a); err != nil {
		return model.Work{}, err
	}
	if tags == nil || len(tags) > 3 {
		return model.Work{}, ErrInvalid
	}
	out := make([]model.Tag, 0, len(tags))
	seen := map[string]bool{}
	for _, tag := range tags {
		if !validTag(tag) || seen[tag] {
			return model.Work{}, ErrInvalid
		}
		seen[tag] = true
		out = append(out, model.Tag{Tag: tag, Source: model.TagSourceManual})
	}
	if err := s.Repo.SetTags(a, id, out, now); err != nil {
		return model.Work{}, err
	}
	return s.Get(a, id)
}

func (s *Service) List(a identity.PublicUser, f Filter) ([]model.Work, int64, error) {
	if err := validate(a, f); err != nil {
		return nil, 0, err
	}
	f.Actor = a
	rows, total, err := s.Repo.List(f)
	if err != nil {
		return rows, total, err
	}
	for i := range rows {
		if err := refreshCoverPath(&rows[i]); err != nil {
			return nil, 0, err
		}
	}
	return rows, total, nil
}
func (s *Service) Summary(a identity.PublicUser, f Filter, now time.Time) (Summary, error) {
	if err := validate(a, f); err != nil {
		return Summary{}, err
	}
	f.Actor = a
	zone := time.FixedZone("Asia/Shanghai", 8*3600)
	local := now.In(zone)
	from := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, zone).UTC()
	return s.Repo.Summary(f, from, from.Add(24*time.Hour))
}

// RecordPublication is internal-only. The publishing service has already
// verified exact original-attempt evidence before entering this transaction.
func RecordPublication(tx *gorm.DB, v model.Work) (model.Work, error) {
	hash, err := hex.DecodeString(v.VideoSHA256)
	if !platform.IsPublishable(v.Platform) || strings.TrimSpace(v.PlatformWorkID) == "" || len(v.PlatformWorkID) > 255 || v.WorkURL == "" || len(v.WorkURL) > 2048 || v.PlatformAccountUID == "" || v.MediaAccountID == 0 || v.OperatorID <= 0 || v.TeamID <= 0 || v.CategoryID <= 0 || v.PublicationID == 0 || v.AttemptID == 0 || v.CompositeOutputID <= 0 || strings.TrimSpace(v.Title) == "" || utf8.RuneCountInString(v.Title) > 1000 || v.CoverFileID <= 0 || err != nil || len(hash) != 32 || v.PublishedAt.IsZero() || v.FirstObservedAt.IsZero() || v.PublishedAt.After(v.FirstObservedAt) {
		return model.Work{}, ErrInvalid
	}
	if err := files.LockAvailable(tx, []int64{v.CoverFileID}); err != nil {
		return model.Work{}, err
	}
	f, err := files.ReadSavedReference(tx, v.CoverFileID)
	if err != nil {
		return model.Work{}, err
	}
	v.CoverResourcePath = files.AccessPath(f)
	return (repository.Store{DB: tx}).Record(v)
}
func CheckFileReferences(tx *gorm.DB, id int64) error {
	used, err := repository.FileReferenced(tx, id)
	if err != nil {
		return err
	}

	if used {
		return files.ErrInUse
	}
	return nil
}

func CheckReplicationFileReferences(tx *gorm.DB, id int64) error {
	used, err := repository.ReplicationFileReferenced(tx, id)
	if err == nil && used {
		return files.ErrInUse
	}
	return err
}

func ListWorkFileReferences(a identity.PublicUser, id int64) ([]uint64, error) {
	return repository.ListWorkFileReferences(database.DB(), a, id)
}

func ListReplicationFileReferences(a identity.PublicUser, id int64) ([]uint64, error) {
	return repository.ListReplicationFileReferences(database.DB(), a, id)
}
