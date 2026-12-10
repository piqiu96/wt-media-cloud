package interaction

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
)

const (
	templateScopeTeam     = "team"
	templateScopePersonal = "personal"
	templateTypeReply     = "reply"
	templateTypeFirst     = "first_comment"
)

var (
	errTemplateInvalid   = errors.New("invalid comment template input")
	errTemplateForbidden = errors.New("comment template access forbidden")
	errTemplateNotFound  = errors.New("comment template not found")
	errTemplateConflict  = errors.New("comment template revision conflict")
)

type commentTemplate struct {
	ID           uint64            `json:"id,string"`
	TeamID       uint64            `json:"team_id,string"`
	Scope        string            `json:"scope"`
	OwnerID      uint64            `json:"owner_id,string"`
	CategoryID   uint64            `json:"category_id,string"`
	Platform     string            `json:"platform"`
	TemplateType string            `json:"template_type"`
	Title        string            `json:"title"`
	Content      string            `json:"content"`
	Enabled      bool              `json:"enabled"`
	Revision     uint64            `json:"revision,string"`
	CreatedAt    templateTimestamp `json:"created_at" gorm:"autoCreateTime:false"`
	UpdatedAt    templateTimestamp `json:"updated_at" gorm:"autoUpdateTime:false"`
}

func (commentTemplate) TableName() string { return "comment_template" }

type templateFilter struct {
	teamID       uint64
	scope        string
	categoryID   *uint64
	platform     string
	templateType string
	enabled      *bool
}

type templateChanges struct {
	CategoryID   *string `json:"category_id"`
	Platform     *string `json:"platform"`
	TemplateType *string `json:"template_type"`
	Title        *string `json:"title"`
	Content      *string `json:"content"`
	Enabled      *bool   `json:"enabled"`
}

type createTemplateInput struct {
	TeamID *string `json:"team_id"`
	Scope  string  `json:"scope"`
	templateChanges
}

type updateTemplateInput struct {
	Revision string  `json:"revision"`
	Scope    *string `json:"scope"`
	templateChanges
}

type templateService struct{ repo templateRepository }

func validTemplateActor(a identity.PublicUser) bool {
	if a.ID <= 0 || a.Status != identity.UserStatusEnabled {
		return false
	}
	return a.Role == identity.RoleAdmin ||
		(a.Role == identity.RoleOperator || a.Role == identity.RoleSeniorOperator) && a.TeamID != nil && *a.TeamID > 0
}

func canReadTemplate(a identity.PublicUser, item commentTemplate) bool {
	if a.Role == identity.RoleAdmin {
		return item.Scope == templateScopeTeam
	}
	return item.TeamID == uint64(*a.TeamID) &&
		(item.Scope == templateScopeTeam || item.Scope == templateScopePersonal && item.OwnerID == uint64(a.ID))
}

func canWriteTemplate(a identity.PublicUser, item commentTemplate) bool {
	if !canReadTemplate(a, item) {
		return false
	}
	if item.Scope == templateScopePersonal || a.Role == identity.RoleAdmin {
		return true
	}
	if a.Role != identity.RoleSeniorOperator {
		return false
	}
	return item.CategoryID == 0 || a.CanAccess(0, a.TeamID, identity.CategoryID(item.CategoryID))
}

func validTemplateType(value string) bool {
	return value == templateTypeReply || value == templateTypeFirst
}

func validTemplatePlatform(value string) bool {
	return value == "" || platform.IsPublishable(value)
}

const templateTimestampLayout = "2006-01-02 15:04:05.000000"

type templateTimestamp struct{ time.Time }

// DATETIME 不携带时区。按字面 UTC 字符串读写，避免 MySQL 驱动按连接时区转换。
func (v templateTimestamp) Value() (driver.Value, error) {
	return v.UTC().Format(templateTimestampLayout), nil
}

func (v *templateTimestamp) Scan(src any) error {
	var raw string
	switch value := src.(type) {
	case string:
		raw = value
	case []byte:
		raw = string(value)
	default:
		return fmt.Errorf("invalid comment template timestamp type %T", src)
	}
	parsed, err := time.Parse(templateTimestampLayout, raw)
	v.Time = parsed
	return err
}

func templateNow() templateTimestamp {
	return templateTimestamp{time.Now().UTC().Truncate(time.Microsecond)}
}

func (s templateService) list(ctx context.Context, a identity.PublicUser, f templateFilter) ([]commentTemplate, error) {
	if !validTemplateActor(a) {
		return nil, errTemplateForbidden
	}
	if f.scope != "" && f.scope != "all" && f.scope != templateScopeTeam && f.scope != templateScopePersonal ||
		!validTemplatePlatform(f.platform) ||
		f.templateType != "" && !validTemplateType(f.templateType) {
		return nil, errTemplateInvalid
	}
	if a.Role != identity.RoleAdmin {
		team := uint64(*a.TeamID)
		if f.teamID != 0 && f.teamID != team {
			return nil, errTemplateForbidden
		}
	}
	return s.repo.list(ctx, a, f)
}

func (ch templateChanges) apply(item *commentTemplate) error {
	if ch.CategoryID != nil {
		id, err := parseTemplateDecimal(*ch.CategoryID, true)
		if err != nil || id > math.MaxInt64 {
			return errTemplateInvalid
		}
		item.CategoryID = id
	}
	if ch.Platform != nil {
		item.Platform = strings.TrimSpace(*ch.Platform)
	}
	if ch.TemplateType != nil {
		item.TemplateType = *ch.TemplateType
	}
	if ch.Title != nil {
		item.Title = *ch.Title
	}
	if ch.Content != nil {
		item.Content = *ch.Content
	}
	if ch.Enabled != nil {
		item.Enabled = *ch.Enabled
	}
	if !validTemplatePlatform(item.Platform) || !validTemplateType(item.TemplateType) || strings.TrimSpace(item.Title) == "" || utf8.RuneCountInString(item.Title) > 128 ||
		strings.TrimSpace(item.Content) == "" || utf8.RuneCountInString(item.Content) > 4096 {
		return errTemplateInvalid
	}
	item.Title = strings.TrimSpace(item.Title)
	return nil
}

func checkTemplateCategory(r templateRepository, id uint64) error {
	if id == 0 {
		return nil
	}
	valid, err := r.activeGameCategory(id)
	if err != nil {
		return err
	}
	if !valid {
		return errTemplateInvalid
	}
	return nil
}

func (s templateService) create(ctx context.Context, a identity.PublicUser, in createTemplateInput) (commentTemplate, error) {
	if !validTemplateActor(a) {
		return commentTemplate{}, errTemplateForbidden
	}
	if in.Scope != templateScopeTeam && in.Scope != templateScopePersonal {
		return commentTemplate{}, errTemplateInvalid
	}
	var teamID uint64
	if in.TeamID != nil {
		var err error
		teamID, err = parseTemplateDecimal(*in.TeamID, false)
		if err != nil {
			return commentTemplate{}, err
		}
	}
	if a.Role == identity.RoleAdmin {
		if in.Scope != templateScopeTeam {
			return commentTemplate{}, errTemplateForbidden
		}
		if teamID == 0 {
			return commentTemplate{}, errTemplateInvalid
		}
	} else {
		if teamID != 0 && teamID != uint64(*a.TeamID) {
			return commentTemplate{}, errTemplateForbidden
		}
		teamID = uint64(*a.TeamID)
	}

	now := templateNow()
	item := commentTemplate{TeamID: teamID, Scope: in.Scope, Enabled: true, Revision: 1, CreatedAt: now, UpdatedAt: now}
	if in.Scope == templateScopePersonal {
		item.OwnerID = uint64(a.ID)
	}
	if err := in.apply(&item); err != nil {
		return commentTemplate{}, err
	}
	if !canWriteTemplate(a, item) {
		return commentTemplate{}, errTemplateForbidden
	}
	err := s.repo.transaction(ctx, func(r templateRepository) error {
		if err := checkTemplateCategory(r, item.CategoryID); err != nil {
			return err
		}
		return r.create(&item)
	})
	return item, err
}

func (s templateService) change(ctx context.Context, a identity.PublicUser, id, revision uint64, apply func(templateRepository, commentTemplate) error) error {
	if !validTemplateActor(a) {
		return errTemplateForbidden
	}
	return s.repo.transaction(ctx, func(r templateRepository) error {
		// 归属、类目授权与版本基于同一条锁定记录判断，避免并发修改后用旧权限写入。
		item, err := r.lock(a, id)
		if err != nil {
			return err
		}
		if !canReadTemplate(a, item) {
			return errTemplateNotFound
		}
		if !canWriteTemplate(a, item) {
			return errTemplateForbidden
		}
		if revision != item.Revision {
			return errTemplateConflict
		}
		return apply(r, item)
	})
}

func (s templateService) update(ctx context.Context, a identity.PublicUser, id uint64, in updateTemplateInput) (commentTemplate, error) {
	revision, err := parseTemplateDecimal(in.Revision, false)
	if err != nil || (in.CategoryID == nil && in.Platform == nil && in.TemplateType == nil && in.Title == nil && in.Content == nil && in.Enabled == nil) {
		return commentTemplate{}, errTemplateInvalid
	}
	var result commentTemplate
	err = s.change(ctx, a, id, revision, func(r templateRepository, item commentTemplate) error {
		if in.Scope != nil && *in.Scope != item.Scope {
			return errTemplateInvalid
		}
		oldCategory := item.CategoryID
		if err := in.apply(&item); err != nil {
			return err
		}
		if item.CategoryID != oldCategory {
			if !canWriteTemplate(a, item) {
				return errTemplateForbidden
			}
			if err := checkTemplateCategory(r, item.CategoryID); err != nil {
				return err
			}
		}
		if item.Revision == math.MaxUint64 {
			return errTemplateConflict
		}
		item.Revision++
		item.UpdatedAt = templateNow()
		result = item
		return r.update(item)
	})
	return result, err
}

func (s templateService) delete(ctx context.Context, a identity.PublicUser, id, revision uint64) error {
	return s.change(ctx, a, id, revision, templateRepository.delete)
}

func (s templateService) copyToPersonal(ctx context.Context, a identity.PublicUser, id uint64) (commentTemplate, error) {
	if !validTemplateActor(a) || a.Role == identity.RoleAdmin {
		return commentTemplate{}, errTemplateForbidden
	}
	var result commentTemplate
	err := s.repo.transaction(ctx, func(r templateRepository) error {
		item, err := r.lock(a, id)
		if err != nil {
			return err
		}
		if !canReadTemplate(a, item) || item.Scope != templateScopeTeam || !item.Enabled {
			return errTemplateNotFound
		}
		now := templateNow()
		item.ID, item.Scope, item.OwnerID, item.Revision = 0, templateScopePersonal, uint64(a.ID), 1
		item.CreatedAt, item.UpdatedAt = now, now
		result = item
		return r.create(&result)
	})
	return result, err
}
