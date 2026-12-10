package interaction

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	driver "github.com/go-sql-driver/mysql"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/infra/database/migration"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/api"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func templateLiveDB(t *testing.T) *gorm.DB {
	t.Helper()
	raw := os.Getenv("WT_MEDIA_TEMPLATE_TEST_MYSQL_DSN")
	if raw == "" {
		t.Skip("set WT_MEDIA_TEMPLATE_TEST_MYSQL_DSN to an isolated MySQL 8 server")
	}
	dsn, err := driver.ParseDSN(raw)
	if err != nil {
		t.Fatal(err)
	}
	if dsn.DBName != "" || dsn.Net != "tcp" {
		t.Fatal("expected a server-level TCP DSN for an isolated MySQL instance")
	}
	host, portString, err := net.SplitHostPort(dsn.Addr)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portString)
	if err != nil {
		t.Fatal(err)
	}
	root, err := gorm.Open(gormmysql.Open(dsn.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	rootSQL, err := root.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rootSQL.Close() })
	schema := fmt.Sprintf("wt_comment_template_test_%d", time.Now().UnixNano())
	if err := root.Exec("CREATE DATABASE " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Exec("DROP DATABASE " + schema).Error; err != nil {
			t.Error(err)
		}
	})
	if err := database.Initialize([]config.DatabaseConfig{{
		Name: "primary", Host: host, Port: port, Database: schema, Username: dsn.User, Password: dsn.Passwd,
		ParseTime: true, Location: "Asia/Shanghai", Charset: "utf8mb4", Pool: config.DatabasePoolConfig{MaxOpen: 8},
	}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	db := database.DB()
	migrations, err := migration.LoadDir(filepath.Join("..", "..", "..", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	var baseline, templateMigration []migration.Migration
	for _, m := range migrations {
		switch {
		case m.Version < "20261208_135_":
			baseline = append(baseline, m)
		case m.Version == "20261208_135_comment_template" || m.Version == "20261210_139_interaction_template_platform_and_step_interval":
			templateMigration = append(templateMigration, m)
		}
	}
	if len(templateMigration) != 2 {
		t.Fatal("comment template migrations missing")
	}
	ctx := context.Background()
	if _, err := migration.Apply(ctx, db, baseline); err != nil {
		t.Fatal(err)
	}
	if got, err := migration.Apply(ctx, db, templateMigration); len(got) != 1 || err != nil {
		t.Fatalf("apply template migration: %v %v", got, err)
	}
	if got, err := migration.Apply(ctx, db, templateMigration); len(got) != 0 || err != nil {
		t.Fatalf("replay template migration: %v %v", got, err)
	}
	return db
}

const templateTestPassword = "template-tests-local"

func templateTestValue[T any](t *testing.T, value T, err error) T {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func templateTestCall(h *server.Hertz, token, method, path, text string) (int, []byte) {
	var body *ut.Body
	if text != "" {
		body = &ut.Body{Body: strings.NewReader(text), Len: len(text)}
	}
	headers := []ut.Header{{Key: "Content-Type", Value: "application/json"}}
	if token != "" {
		headers = append(headers, ut.Header{Key: "Cookie", Value: middleware.SessionCookieName + "=" + token})
	}
	r := ut.PerformRequest(h.Engine, method, commentTemplatePath+path, body, headers...).Result()
	return r.StatusCode(), r.Body()
}

func TestTemplateLiveRoutes(t *testing.T) {
	db := templateLiveDB(t)
	admin, err := identity.BootstrapAdmin("template_admin", templateTestPassword)
	if err != nil {
		t.Fatal(err)
	}
	team, err := identity.CreateTeam(admin.ID, "模板甲组")
	team = templateTestValue(t, team, err)
	other, err := identity.CreateTeam(admin.ID, "模板乙组")
	other = templateTestValue(t, other, err)
	category, err := identity.CreateCategory(admin.ID, identity.CategoryTypeGame, "模板游戏甲", "")
	category = templateTestValue(t, category, err)
	otherCategory, err := identity.CreateCategory(admin.ID, identity.CategoryTypeGame, "模板游戏乙", "")
	otherCategory = templateTestValue(t, otherCategory, err)
	aiCategory, err := identity.CreateCategory(admin.ID, identity.CategoryTypeGame, "历史 AI 类目", "")
	aiCategory = templateTestValue(t, aiCategory, err)
	if err := db.Exec("UPDATE categories SET type = ? WHERE id = ?", identity.CategoryTypeAI, aiCategory.ID).Error; err != nil {
		t.Fatal(err)
	}

	login := func(username string) string {
		result, err := identity.Login(username, templateTestPassword)
		return templateTestValue(t, result, err).Token
	}
	operator := func(name string, role identity.Role, teamID identity.TeamID) (identity.PublicUser, string) {
		user, err := identity.CreateUser(admin.ID, identity.CreateUserInput{
			Username: name, Password: templateTestPassword, Role: role, TeamID: &teamID, CategoryIDs: []identity.CategoryID{category.ID},
		})
		return templateTestValue(t, user, err), login(name)
	}
	adminToken := login(admin.Username)
	_, senior := operator("template_senior", identity.RoleSeniorOperator, team.ID)
	owner, member := operator("template_member", identity.RoleOperator, team.ID)
	_, teammate := operator("template_teammate", identity.RoleOperator, team.ID)
	_, outsider := operator("template_outsider", identity.RoleSeniorOperator, other.ID)

	h := server.New()
	h.Use(middleware.IdentityContext())
	RegisterTemplateRoutes(h)
	call := func(t *testing.T, token, method, path, body string, want int, errorType string) json.RawMessage {
		t.Helper()
		status, raw := templateTestCall(h, token, method, path, body)
		var envelope struct {
			ErrCode int             `json:"errcode"`
			Data    json.RawMessage `json:"data"`
			Error   *api.ApiError   `json:"error"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil || status != want || (envelope.ErrCode == 0) != (want == 200) ||
			(errorType != "" && (envelope.Error == nil || envelope.Error.Type != errorType)) {
			t.Fatalf("%s %s: expected %d %s, got %d %s (%v)", method, path, want, errorType, status, raw, err)
		}
		return envelope.Data
	}
	item := func(t *testing.T, raw json.RawMessage) commentTemplate {
		t.Helper()
		var result commentTemplate
		if err := json.Unmarshal(raw, &result); err != nil || result.ID == 0 || result.TeamID == 0 || result.Revision == 0 {
			t.Fatalf("invalid template response %s: %v", raw, err)
		}
		return result
	}
	list := func(t *testing.T, token, query string, ids ...uint64) []commentTemplate {
		t.Helper()
		raw := call(t, token, "GET", query, "", 200, "")
		var data struct {
			Items []commentTemplate `json:"items"`
			Total int               `json:"total"`
		}
		if err := json.Unmarshal(raw, &data); err != nil || data.Items == nil || data.Total != len(ids) || len(data.Items) != len(ids) {
			t.Fatalf("list %s expected %v, got %s (%v)", query, ids, raw, err)
		}
		for i, id := range ids {
			if data.Items[i].ID != id {
				t.Fatalf("list %s expected %v, got %s", query, ids, raw)
			}
		}
		return data.Items
	}
	path := func(v commentTemplate) string { return fmt.Sprintf("/%d", v.ID) }
	teamTemplate := `{"scope":"team","template_type":"first_comment","title":"首评","content":"  评论区聊聊！\n"}`
	personalTemplate := `{"scope":"personal","category_id":"0","template_type":"reply","title":"回复","content":"看简介"}`

	list(t, member, "")
	call(t, member, "POST", "", teamTemplate, 403, "comment_template_forbidden")
	call(t, adminToken, "POST", "", teamTemplate, 400, "comment_template_invalid")
	call(t, adminToken, "POST", "", personalTemplate, 403, "comment_template_forbidden")
	call(t, member, "POST", "", fmt.Sprintf(`{"team_id":"%d",%s`, other.ID, personalTemplate[1:]), 403, "comment_template_forbidden")
	call(t, adminToken, "POST", "", `{"team_id":"9999999",`+teamTemplate[1:], 400, "comment_template_invalid")
	call(t, senior, "POST", "", fmt.Sprintf(`{"category_id":"%d",%s`, otherCategory.ID, teamTemplate[1:]), 403, "comment_template_forbidden")
	call(t, member, "POST", "", strings.Replace(personalTemplate, `"category_id":"0"`, fmt.Sprintf(`"category_id":"%d"`, aiCategory.ID), 1), 400, "comment_template_invalid")

	// 大于 JavaScript 安全整数的 ID 经过 MySQL、HTTP 与路径解析后仍精确。
	if err := db.Exec("ALTER TABLE comment_template AUTO_INCREMENT = 9007199254740993").Error; err != nil {
		t.Fatal(err)
	}
	pub := item(t, call(t, senior, "POST", "", fmt.Sprintf(`{"category_id":"%d",%s`, category.ID, teamTemplate[1:]), 200, ""))
	if pub.ID != 9007199254740993 || pub.TeamID != uint64(team.ID) || pub.OwnerID != 0 || pub.Revision != 1 || pub.CategoryID != uint64(category.ID) ||
		!pub.Enabled || pub.Content != "  评论区聊聊！\n" || pub.CreatedAt.Location() != time.UTC || time.Since(pub.CreatedAt.Time).Abs() > time.Minute {
		t.Fatalf("incorrect public record: %+v", pub)
	}
	priv := item(t, call(t, member, "POST", "", personalTemplate, 200, ""))
	otherPub := item(t, call(t, adminToken, "POST", "", fmt.Sprintf(`{"team_id":"%d",%s`, other.ID, teamTemplate[1:]), 200, ""))
	if priv.Scope != "personal" || priv.OwnerID != uint64(owner.ID) || priv.TeamID != uint64(team.ID) || priv.CategoryID != 0 || otherPub.TeamID != uint64(other.ID) {
		t.Fatalf("incorrect ownership: private=%+v other=%+v", priv, otherPub)
	}
	rows := list(t, member, "?scope=all", priv.ID, pub.ID)
	if !rows[1].CreatedAt.Equal(pub.CreatedAt.Time) || !rows[1].UpdatedAt.Equal(pub.UpdatedAt.Time) {
		t.Fatalf("persisted timestamps differ from response: %+v vs %+v", rows[1], pub)
	}
	list(t, member, "?scope=personal&category_id=0&template_type=reply&enabled=true", priv.ID)
	list(t, teammate, "", pub.ID)
	list(t, senior, "", pub.ID)
	list(t, outsider, "", otherPub.ID)
	list(t, adminToken, "", otherPub.ID, pub.ID)
	list(t, adminToken, fmt.Sprintf("?scope=team&team_id=%d&category_id=%d", team.ID, category.ID), pub.ID)
	list(t, adminToken, "?scope=personal")
	call(t, teammate, "GET", fmt.Sprintf("?team_id=%d", other.ID), "", 403, "comment_template_forbidden")
	call(t, member, "GET", "?enabled=1", "", 400, "comment_template_invalid")

	edit := `{"revision":"1","title":"已编辑"}`
	for _, token := range []string{teammate, senior, adminToken, outsider} {
		call(t, token, "PUT", path(priv), edit, 404, "comment_template_not_found")
		call(t, token, "DELETE", path(priv)+"?revision=1", "", 404, "comment_template_not_found")
	}
	call(t, member, "PUT", path(pub), edit, 403, "comment_template_forbidden")
	call(t, member, "DELETE", path(pub)+"?revision=1", "", 403, "comment_template_forbidden")
	call(t, outsider, "POST", path(pub)+"/copy-to-personal", "{}", 404, "comment_template_not_found")
	call(t, adminToken, "POST", path(pub)+"/copy-to-personal", "", 403, "comment_template_forbidden")
	call(t, teammate, "POST", path(priv)+"/copy-to-personal", "", 404, "comment_template_not_found")
	call(t, senior, "PUT", path(pub), fmt.Sprintf(`{"revision":"1","category_id":"%d"}`, otherCategory.ID), 403, "comment_template_forbidden")

	copy := item(t, call(t, member, "POST", path(pub)+"/copy-to-personal", "{}", 200, ""))
	if copy.ID == pub.ID || copy.Scope != "personal" || copy.OwnerID != uint64(owner.ID) || copy.Revision != 1 || !copy.Enabled ||
		copy.TeamID != pub.TeamID || copy.CategoryID != pub.CategoryID || copy.TemplateType != pub.TemplateType || copy.Title != pub.Title || copy.Content != pub.Content {
		t.Fatalf("incorrect copy: %+v from %+v", copy, pub)
	}
	for _, body := range []string{
		`{"revision":1,"enabled":false}`, `{"revision":"01","enabled":false}`, `{"revision":"1","enabled":null}`,
		`{"revision":"1","scope":"team","enabled":false}`, `{"revision":"1","owner_id":"77"}`,
		`{"revision":"1"}`, `{"revision":"1","title":"  "}`,
	} {
		call(t, member, "PUT", path(copy), body, 400, "comment_template_invalid")
	}
	call(t, member, "DELETE", path(copy), "", 400, "comment_template_invalid")
	updated := item(t, call(t, member, "PUT", path(copy), `{"revision":"1","scope":"personal","title":"我的首评","enabled":false}`, 200, ""))
	if updated.Revision != 2 || updated.Title != "我的首评" || updated.Enabled || updated.Content != pub.Content {
		t.Fatalf("partial update did not preserve remaining fields: %+v", updated)
	}
	list(t, member, "?scope=personal&enabled=false", copy.ID)
	list(t, teammate, "?scope=personal&enabled=false")
	call(t, member, "PUT", path(copy), edit, 409, "comment_template_revision_conflict")
	call(t, member, "DELETE", path(copy)+"?revision=1", "", 409, "comment_template_revision_conflict")
	list(t, member, "?scope=personal", copy.ID, priv.ID)
	call(t, member, "DELETE", path(copy)+"?revision=2", "", 200, "")
	list(t, member, "?scope=personal", priv.ID)

	t.Run("concurrent revision", func(t *testing.T) {
		start := make(chan struct{})
		statuses := make(chan int, 2)
		for _, title := range []string{"并发甲", "并发乙"} {
			go func() {
				<-start
				status, _ := templateTestCall(h, senior, "PUT", path(pub), fmt.Sprintf(`{"revision":"1","title":%q}`, title))
				statuses <- status
			}()
		}
		close(start)
		first, second := <-statuses, <-statuses
		if !(first == 200 && second == 409 || first == 409 && second == 200) {
			t.Fatalf("expected one successful edit and one stale write, got %d and %d", first, second)
		}
		v := list(t, member, "?scope=team", pub.ID)[0]
		if v.Revision != 2 || (v.Title != "并发甲" && v.Title != "并发乙") {
			t.Fatalf("unexpected persisted revision: %+v", v)
		}
	})
	disabled := item(t, call(t, adminToken, "PUT", path(pub), `{"revision":"2","enabled":false}`, 200, ""))
	if disabled.Enabled || disabled.Revision != 3 {
		t.Fatalf("public template not disabled: %+v", disabled)
	}
	list(t, member, "?scope=team&enabled=true")
	call(t, member, "POST", path(pub)+"/copy-to-personal", "", 404, "comment_template_not_found")
	call(t, adminToken, "DELETE", path(pub)+"?revision=3", "", 200, "")
	list(t, member, "?scope=team")
	list(t, member, "?scope=personal", priv.ID)

	t.Run("team selection and assigned category maintenance", func(t *testing.T) {
		outOfScope := item(t, call(t, adminToken, "POST", "", fmt.Sprintf(`{"team_id":"%d","category_id":"%d",%s`, team.ID, otherCategory.ID, teamTemplate[1:]), 200, ""))
		list(t, teammate, fmt.Sprintf("?category_id=%d", otherCategory.ID), outOfScope.ID)
		call(t, senior, "PUT", path(outOfScope), edit, 403, "comment_template_forbidden")
		copied := item(t, call(t, teammate, "POST", path(outOfScope)+"/copy-to-personal", "", 200, ""))
		if copied.CategoryID != uint64(otherCategory.ID) || copied.Scope != "personal" {
			t.Fatalf("incorrect copy outside assigned category: %+v", copied)
		}
		item(t, call(t, teammate, "PUT", path(copied), edit, 200, ""))
		list(t, senior, "?scope=personal")
	})
}
