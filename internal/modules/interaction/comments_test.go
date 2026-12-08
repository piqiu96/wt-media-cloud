package interaction

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestCommentRoutesRequireAuthentication(t *testing.T) {
	h := server.New()
	RegisterCommentRoutes(h, nil)
	for _, route := range [][2]string{
		{http.MethodGet, "/api/v1/comment"},
		{http.MethodPost, "/api/v1/comment/sync"},
		{http.MethodPost, "/api/v1/comment/batch-action"},
		{http.MethodPost, "/api/v1/comment/42/ai-draft"},
		{http.MethodGet, "/api/v1/work/42/comment-preview"},
	} {
		if got := ut.PerformRequest(h.Engine, route[0], route[1], nil).Result().StatusCode(); got != http.StatusUnauthorized {
			t.Errorf("%s %s returned %d", route[0], route[1], got)
		}
	}
}

func commentTestDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: conn, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

func TestCommentBatchRollsBackAllPlatforms(t *testing.T) {
	db, mock := commentTestDB(t)
	team := identity.TeamID(10)
	actor := identity.PublicUser{ID: 3, TeamID: &team, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{6}}
	now := time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)
	failure := errors.New("second platform creation failed")
	var tasks []TaskInput
	svc := commentService{repo: commentRepository{db: db}, createTask: func(tx *gorm.DB, a identity.PublicUser, in TaskInput, start bool, at time.Time) (Task, error) {
		if a.ID != actor.ID || !start || !at.Equal(now) {
			t.Fatalf("wrong creation context: %v, %v, %v", a.ID, start, at)
		}
		tasks = append(tasks, in)
		if len(tasks) == 2 {
			return Task{}, failure
		}
		if err := tx.Exec("INSERT INTO task_probe (id) VALUES (99)").Error; err != nil {
			return Task{}, err
		}
		return Task{ID: 99}, nil
	}}
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .*FROM `interaction_task`.*request_key.*FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery("SELECT .*FROM work_comment AS c.*w.team_id.*w.operator_id.*w.category_id IN.*c.id IN").
		WithArgs(team, actor.ID, 6, 12, 20, 21).
		WillReturnRows(sqlmock.NewRows([]string{"id", "work_id", "platform", "platform_comment_id"}).
			AddRow(12, 1, "bilibili", "b-7").AddRow(20, 2, "baidu", "90012").AddRow(21, 2, "baidu", "90013"))
	mock.ExpectExec("INSERT INTO task_probe").WillReturnResult(sqlmock.NewResult(99, 1))
	mock.ExpectRollback()
	content := " 谢谢！ "
	ids, err := svc.batchAction(context.Background(), actor, commentBatchInput{CommentIDs: []string{"20", "12", "21"}, Action: "reply", Content: &content, PinReply: true, RequestKey: "same-request"}, now)
	if !errors.Is(err, failure) || ids != nil || len(tasks) != 2 {
		t.Fatalf("ids=%v, err=%v, calls=%d", ids, err, len(tasks))
	}
	want := []ItemInput{
		{WorkID: 2, Actions: []Action{{Step: 1, Action: "reply", Params: &ActionParams{Content: "谢谢！", TargetCommentID: "90012"}}, {Step: 2, Action: "pin", Params: &ActionParams{TargetFromStep: 1}}}},
		{WorkID: 2, Actions: []Action{{Step: 1, Action: "reply", Params: &ActionParams{Content: "谢谢！", TargetCommentID: "90013"}}, {Step: 2, Action: "pin", Params: &ActionParams{TargetFromStep: 1}}}},
	}
	if !reflect.DeepEqual(tasks[0].Items, want) || tasks[0].RequestKey == tasks[1].RequestKey {
		t.Fatalf("wrong platform partition or steps: %+v", tasks)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestCommentAIDraftUsesAuthorizedWorkContext(t *testing.T) {
	db, mock := commentTestDB(t)
	team := identity.TeamID(10)
	actor := identity.PublicUser{ID: 3, TeamID: &team, Role: identity.RoleSeniorOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{6}}
	calls := 0
	svc := commentService{repo: commentRepository{db: db}, generateJSON: func(_ context.Context, system, user string) (string, error) {
		calls++
		var facts map[string]string
		if err := json.Unmarshal([]byte(user), &facts); err != nil || facts["work_title"] != "作品标题" || facts["comment"] != "在哪里玩？" || system == "" {
			t.Fatalf("wrong AI context: %s, %v", user, err)
		}
		return `{"content":" 谢谢关注！ "}`, nil
	}}
	mock.ExpectQuery("SELECT .*FROM work_comment AS c.*w.team_id.*w.category_id IN.*c.id").
		WithArgs(false, team, 6, 42, 1).
		WillReturnRows(sqlmock.NewRows([]string{"work_title", "content", "platform"}).AddRow("作品标题", "在哪里玩？", "baidu"))
	got, err := svc.aiDraft(context.Background(), actor, 42)
	if err != nil || got != "谢谢关注！" || calls != 1 {
		t.Fatalf("draft=%q calls=%d err=%v", got, calls, err)
	}
	mock.ExpectQuery("SELECT .*FROM work_comment AS c.*w.team_id.*w.category_id IN.*c.id").
		WithArgs(false, team, 6, 43, 1).
		WillReturnRows(sqlmock.NewRows([]string{"content"}))
	if _, err := svc.aiDraft(context.Background(), actor, 43); !errors.Is(err, ErrInteractionNotFound) || calls != 1 {
		t.Fatalf("out of scope AI draft called model: calls=%d err=%v", calls, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
