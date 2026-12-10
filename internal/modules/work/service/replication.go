package service

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	accountmodel "github.com/wt-media/wt-media-cloud/internal/modules/mediaaccount/model"
	accounts "github.com/wt-media/wt-media-cloud/internal/modules/mediaaccount/service"
	production "github.com/wt-media/wt-media-cloud/internal/modules/production/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/repository"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
	"gorm.io/gorm"
)

var ErrReplicationConflict = repository.ErrReplicationConflict

type ReplicationFilter = repository.ReplicationFilter

type ReplicationInput struct {
	Name              string                  `json:"name"`
	Mode              string                  `json:"mode"`
	SourceWorkID      uint64                  `json:"source_work_id,string"`
	SourceURL         string                  `json:"source_url"`
	ReferenceTitle    string                  `json:"reference_title"`
	CategoryID        int64                   `json:"category_id,string"`
	Platform          string                  `json:"platform"`
	ComposeStrategyID int64                   `json:"compose_strategy_id,string"`
	TargetCount       uint                    `json:"target_count"`
	AccountIDs        []string                `json:"account_ids"`
	ContentPreset     model.ReplicationPreset `json:"content_preset"`
	StartImmediately  bool                    `json:"start_immediately,omitempty"`
	RequestKey        string                  `json:"request_key"`
	ExpectedRevision  uint64                  `json:"expected_revision,string"`
}

type ReplicationCommand struct {
	ExpectedRevision uint64 `json:"expected_revision,string"`
	RequestKey       string `json:"request_key"`
	ItemID           uint64 `json:"item_id,string"`
	FileID           int64  `json:"file_id,string"`
}

type ReplicationService struct{ Repo repository.ReplicationStore }

func WiredReplication() ReplicationService {
	return ReplicationService{Repo: repository.ReplicationStore{DB: database.DB()}}
}

func (s ReplicationService) List(a identity.PublicUser, f ReplicationFilter) ([]model.ReplicationTask, int64, error) {
	if a.ID <= 0 || a.Status != identity.UserStatusEnabled {
		return nil, 0, ErrNotFound
	}
	if f.Page < 1 || f.Page > 1_000_000 || f.PageSize < 1 || f.PageSize > 100 || f.Status != "" && !model.ValidReplicationStatus(f.Status) ||
		f.Mode != "" && f.Mode != "internal" && f.Mode != "external" || f.Platform != "" && !replicationPlatform(f.Platform) || utf8.RuneCountInString(f.Keyword) > 100 {
		return nil, 0, ErrInvalid
	}
	return s.Repo.List(a, f)
}

func (s ReplicationService) Get(a identity.PublicUser, id uint64) (model.ReplicationTask, error) {
	task, err := s.Repo.Get(a, id)
	if err == nil {
		task = s.syncReadyPublication(context.Background(), a, task)
	}
	return s.replicationCoverURLs(task, err)
}

func (s ReplicationService) replicationCoverURLs(task model.ReplicationTask, err error) (model.ReplicationTask, error) {
	if err != nil {
		return task, err
	}
	for i := range task.Items {
		item := &task.Items[i]
		if item.CoverFileID == nil {
			continue
		}
		file, err := files.ReadSavedReference(s.Repo.DB, *item.CoverFileID)
		if errors.Is(err, files.ErrNotFound) {
			continue
		}
		if err != nil {
			return model.ReplicationTask{}, err
		}
		item.CoverURL, item.CoverVersion = files.AccessPath(file), file.SHA256
	}
	return task, nil
}

func replicationPlatform(p string) bool { return platform.IsPublishable(p) }

func replicationRequestKey(key string) bool {
	if len(key) < 8 || len(key) > 64 {
		return false
	}
	for _, c := range []byte(key) {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func validateReplicationSource(value string) bool {
	if len(value) > 2048 || strings.ContainsAny(value, " \t\r\n") {
		return false
	}
	parsed, err := url.ParseRequestURI(value)
	if err != nil || parsed.Scheme != "https" && parsed.Scheme != "http" || parsed.User != nil || parsed.Port() != "" {
		return false
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "www.douyin.com", "douyin.com":
		return strings.HasPrefix(parsed.Path, "/video/") && strings.Count(strings.Trim(parsed.Path, "/"), "/") == 1
	case "v.douyin.com":
		return strings.Trim(parsed.Path, "/") != ""
	}
	return false
}

func (s ReplicationService) validateDraft(tx *gorm.DB, a identity.PublicUser, in ReplicationInput, now time.Time) (model.ReplicationTask, error) {
	var task model.ReplicationTask
	if !repository.CanMutateReplication(a) {
		return task, ErrNotFound
	}
	name, title := strings.TrimSpace(in.Name), strings.TrimSpace(in.ReferenceTitle)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 60 || utf8.RuneCountInString(title) > 2000 ||
		in.TargetCount < 1 || in.TargetCount > 50 || len(in.AccountIDs) != int(in.TargetCount) || !replicationPlatform(in.Platform) || in.ComposeStrategyID <= 0 {
		return task, ErrInvalid
	}
	if in.ContentPreset.CoverMode != "" && in.ContentPreset.CoverMode != model.ReplicationCoverDirect && in.ContentPreset.CoverMode != model.ReplicationCoverTemplate {
		return task, ErrInvalid
	}
	coverMode := in.ContentPreset.EffectiveCoverMode()
	if coverMode == model.ReplicationCoverDirect && (in.ContentPreset.CoverTemplateID != 0 || in.ContentPreset.BackgroundImageAssetID != 0) {
		return task, ErrInvalid
	}
	if coverMode == model.ReplicationCoverTemplate && in.ContentPreset.CoverTemplateID == 0 {
		return task, ErrInvalid
	}
	var source *uint64
	var original model.Work
	category := in.CategoryID
	switch in.Mode {
	case "internal":
		if in.SourceWorkID == 0 || in.SourceURL != "" {
			return task, ErrInvalid
		}
		target, err := ReadInteractionWork(tx, a, in.SourceWorkID, false)
		if err != nil {
			return task, err
		}
		if in.CategoryID != 0 && in.CategoryID != target.CategoryID {
			return task, ErrInvalid
		}
		if in.Platform != target.Platform {
			return task, ErrInvalid
		}
		original, source, category = target, &target.ID, target.CategoryID
		if title == "" {
			title = target.Title
		}
	case "external":
		if in.SourceWorkID != 0 || !validateReplicationSource(in.SourceURL) {
			return task, ErrInvalid
		}
	default:
		return task, ErrInvalid
	}
	if category <= 0 || !a.CanAccess(a.ID, a.TeamID, identity.CategoryID(category)) {
		return task, ErrNotFound
	}
	known, found, err := identity.ResolveCategoryIn(tx, identity.CategoryID(category))
	if err != nil {
		return task, err
	}
	if !found || !known.Enabled || known.Type != identity.CategoryTypeGame {
		return task, ErrInvalid
	}
	if coverMode == model.ReplicationCoverTemplate {
		cover, err := ReadReplicationCoverTemplate(a, in.ContentPreset.CoverTemplateID, category, in.Platform)
		if err != nil {
			return task, err
		}
		if in.ContentPreset.BackgroundImageAssetID > 0 {
			if cover.Document.BackgroundMode != "business" {
				return task, ErrInvalid
			}
			if err := ValidateReplicationBackgroundAsset(a, in.ContentPreset.BackgroundImageAssetID, category); err != nil {
				return task, err
			}
		}
	}
	in.ContentPreset.CoverMode = coverMode
	strategy, err := production.GetComposeStrategy(a, in.ComposeStrategyID)
	if err != nil {
		return task, errors.Join(ErrInvalid, err)
	}
	if strategy.OperatorID == nil || *strategy.OperatorID != int64(a.ID) || strategy.TeamID != int64(*a.TeamID) || int64(strategy.CategoryID) != category || strategy.Status != "enabled" {
		return task, ErrInvalid
	}
	styles, defaultStyle := config.Get().AIPrompt.Publish.Copywriting.ForPlatform(in.Platform)
	if in.ContentPreset.CopywritingStyleID == "" {
		in.ContentPreset.CopywritingStyleID = defaultStyle
	}
	if !slices.ContainsFunc(styles, func(st config.CopyStyle) bool { return st.Key == in.ContentPreset.CopywritingStyleID }) {
		return task, ErrInvalid
	}
	seen := map[uint64]bool{}
	uids := map[string]bool{}
	for _, idString := range in.AccountIDs {
		id, err := strconv.ParseUint(idString, 10, 64)
		if err != nil || id == 0 || idString != strconv.FormatUint(id, 10) || seen[id] {
			return task, ErrInvalid
		}
		account, err := accounts.GetOwnedAccountRecord(a, idString, tx)
		if errors.Is(err, accounts.ErrNotFound) || errors.Is(err, accounts.ErrForbidden) {
			return task, ErrNotFound
		}
		if err != nil {
			return task, err
		}
		if account.TeamID == nil || *account.TeamID != *a.TeamID || string(account.Platform) != in.Platform || !account.Enabled || account.IdentificationStatus != accountmodel.IdentificationIdentified ||
			!slices.Contains(account.CategoryIDs, identity.CategoryID(category)) || account.PlatformAccountID == "" || uids[account.PlatformAccountID] ||
			in.Platform == original.Platform && (id == original.MediaAccountID || account.PlatformAccountID == original.PlatformAccountUID) {
			return task, ErrInvalid
		}
		seen[id], uids[account.PlatformAccountID] = true, true
		task.Items = append(task.Items, model.ReplicationItem{ItemOrder: uint(len(task.Items) + 1), MediaAccountID: id, PlatformAccountUID: account.PlatformAccountID, Status: model.ReplicationPending})
	}
	task.Name, task.ReferenceTitle, task.CategoryID = name, title, category
	task.TeamID, task.OperatorID = int64(*a.TeamID), int64(a.ID)
	task.Mode, task.SourceWorkID, task.SourceURL = in.Mode, source, in.SourceURL
	task.Platform, task.ComposeStrategyID, task.TargetCount, task.ContentPreset = in.Platform, in.ComposeStrategyID, in.TargetCount, in.ContentPreset
	task.Status, task.Revision, task.CreatedAt, task.UpdatedAt = model.ReplicationPending, 1, now, now
	return task, nil
}

func (s ReplicationService) Create(a identity.PublicUser, in ReplicationInput, now time.Time) (model.ReplicationTask, error) {
	var empty model.ReplicationTask
	if !repository.CanMutateReplication(a) {
		return empty, ErrNotFound
	}
	if !replicationRequestKey(in.RequestKey) || in.ExpectedRevision != 0 {
		return empty, ErrInvalid
	}
	hash, err := repository.ReplicationDigest(in)
	if err != nil {
		return empty, err
	}
	if v, err := s.Repo.ByRequest(a, in.RequestKey, hash); !errors.Is(err, repository.ErrNotFound) {
		return v, err
	}
	v, err := s.validateDraft(s.Repo.DB, a, in, now)
	if err != nil {
		return empty, err
	}
	if in.StartImmediately {
		v.Status = model.ReplicationMaterialPreparing
		v.Operation = "material"
		v.HasException = false
	}
	v.RequestKey, v.RequestHash = in.RequestKey, hash
	return s.Repo.Create(a, v)
}

func (s ReplicationService) Edit(a identity.PublicUser, id uint64, in ReplicationInput, now time.Time) (model.ReplicationTask, error) {
	if !replicationRequestKey(in.RequestKey) || in.ExpectedRevision == 0 {
		return model.ReplicationTask{}, ErrInvalid
	}
	hash, err := repository.ReplicationDigest(in)
	if err != nil {
		return model.ReplicationTask{}, err
	}
	return s.Repo.Change(a, id, in.RequestKey, hash, in.ExpectedRevision, now, func(tx *gorm.DB, current model.ReplicationTask) error {
		if current.Status != model.ReplicationPending {
			return ErrReplicationConflict
		}
		next, err := s.validateDraft(tx, a, in, now)
		if err != nil {
			return err
		}
		return repository.EditReplicationDraft(tx, current, next, now)
	})
}
