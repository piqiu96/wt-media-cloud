package interaction

import (
	"context"
	"errors"

	driver "github.com/go-sql-driver/mysql"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

type templateRepository struct{ db *gorm.DB }

type templateQueryLogger struct{ logger.Interface }

// 数据库错误与慢查询日志只记录占位符，避免输出私有模板内容。
func (templateQueryLogger) ParamsFilter(_ context.Context, query string, _ ...any) (string, []any) {
	return query, nil
}

func newTemplateRepository(db *gorm.DB) templateRepository {
	return templateRepository{db: db.Session(&gorm.Session{Logger: templateQueryLogger{db.Logger}})}
}

func (r templateRepository) visible(a identity.PublicUser) *gorm.DB {
	q := r.db.Model(&commentTemplate{}).Select(`id, team_id, scope, owner_id, category_id, platform, template_type,
		title, content, enabled, revision, CAST(created_at AS CHAR) AS created_at, CAST(updated_at AS CHAR) AS updated_at`)
	if a.Role == identity.RoleAdmin {
		return q.Where("scope = ?", templateScopeTeam)
	}
	return q.Where("team_id = ? AND (scope = ? OR (scope = ? AND owner_id = ?))", *a.TeamID, templateScopeTeam, templateScopePersonal, a.ID)
}

func (r templateRepository) list(ctx context.Context, a identity.PublicUser, f templateFilter) ([]commentTemplate, error) {
	q := r.visible(a).WithContext(ctx)
	if f.teamID != 0 {
		q = q.Where("team_id = ?", f.teamID)
	}
	if f.scope != "" && f.scope != "all" {
		q = q.Where("scope = ?", f.scope)
	}
	if f.categoryID != nil {
		q = q.Where("category_id = ?", *f.categoryID)
	}
	if f.platform != "" {
		q = q.Where("platform IN ('', ?)", f.platform)
	}
	if f.templateType != "" {
		q = q.Where("template_type = ?", f.templateType)
	}
	if f.enabled != nil {
		q = q.Where("enabled = ?", *f.enabled)
	}
	const maxTemplateListLimit = 500
	items := make([]commentTemplate, 0)
	err := q.Order("id DESC").Limit(maxTemplateListLimit).Find(&items).Error
	return items, err
}

func (r templateRepository) transaction(ctx context.Context, action func(templateRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return action(templateRepository{db: tx})
	})
}

func (r templateRepository) lock(a identity.PublicUser, id uint64) (commentTemplate, error) {
	var item commentTemplate
	result := r.visible(a).Clauses(clause.Locking{Strength: "UPDATE"}).Limit(1).Find(&item, "id = ?", id)
	if result.Error != nil {
		return item, result.Error
	}
	if result.RowsAffected == 0 {
		return item, errTemplateNotFound
	}
	return item, nil
}

func (r templateRepository) create(item *commentTemplate) error {
	err := r.db.Create(item).Error
	var mysqlErr *driver.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1452 {
		// 团队可能在提交前已删除，依靠外键校验无需预读后再写入。
		return errTemplateInvalid
	}
	return err
}

func (r templateRepository) update(item commentTemplate) error {
	return r.db.Model(&item).Select("category_id", "platform", "template_type", "title", "content", "enabled", "revision", "updated_at").Updates(item).Error
}

func (r templateRepository) delete(item commentTemplate) error {
	return r.db.Delete(&item).Error
}

func (r templateRepository) activeGameCategory(id uint64) (bool, error) {
	category, found, err := identity.ResolveCategoryIn(r.db, identity.CategoryID(id))
	return found && category.Enabled && category.Type == identity.CategoryTypeGame, err
}
