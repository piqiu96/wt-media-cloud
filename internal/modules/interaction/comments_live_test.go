package interaction

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	driver "github.com/go-sql-driver/mysql"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database/migration"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func commentsLiveDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("WT_MEDIA_TEST_LIVE_DB") != "1" {
		t.Skip("isolated MySQL requires WT_MEDIA_TEST_LIVE_DB=1")
	}
	config.MustInitializeRuntimePaths()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	connection := cfg.Databases[0]
	dsn := driver.NewConfig()
	dsn.User, dsn.Passwd = connection.Username, connection.Password
	dsn.Net, dsn.Addr = "tcp", net.JoinHostPort(connection.Host, strconv.Itoa(connection.Port))
	dsn.ParseTime, dsn.Loc = true, time.UTC
	root, err := gorm.Open(gormmysql.Open(dsn.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	rootSQL, err := root.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rootSQL.Close() })
	schema := fmt.Sprintf("wt_comments_test_%d", time.Now().UnixNano())
	if err := root.Exec("CREATE DATABASE " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Exec("DROP DATABASE " + schema).Error; err != nil {
			t.Error(err)
		}
	})
	dsn.DBName = schema
	db, err := gorm.Open(gormmysql.Open(dsn.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	dbSQL, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dbSQL.Close() })
	for _, ddl := range []string{
		`CREATE TABLE operation_teams (id BIGINT UNSIGNED PRIMARY KEY) ENGINE=InnoDB`,
		`CREATE TABLE work (id BIGINT UNSIGNED PRIMARY KEY, team_id BIGINT UNSIGNED NOT NULL, operator_id BIGINT UNSIGNED NOT NULL,
			category_id BIGINT UNSIGNED NOT NULL, media_account_id BIGINT UNSIGNED NOT NULL, platform VARCHAR(32) NOT NULL,
			platform_account_uid VARBINARY(255) NOT NULL, title VARCHAR(4000) NOT NULL, account_name VARCHAR(255) NOT NULL, tags_json JSON) ENGINE=InnoDB`,
		`CREATE TABLE audit_logs (id VARCHAR(64) PRIMARY KEY, actor_user_id BIGINT, action VARCHAR(64), target_type VARCHAR(64), target_id VARCHAR(64), summary_json JSON, created_at DATETIME(6))`,
		`CREATE TABLE publication_profile_use (id BIGINT UNSIGNED PRIMARY KEY, kind VARCHAR(20) NOT NULL,
			CONSTRAINT chk_publication_profile_use_subject CHECK (kind IN ('publish','check'))) ENGINE=InnoDB`,
	} {
		if err := db.Exec(ddl).Error; err != nil {
			t.Fatal(err)
		}
	}
	migrations, err := migration.LoadDir(filepath.Join("..", "..", "..", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	var selected []migration.Migration
	for _, m := range migrations {
		if m.Version == "20261208_134_interaction" || m.Version == "20261208_135_comment_template" || m.Version == "20261210_139_interaction_template_platform_and_step_interval" {
			selected = append(selected, m)
		}
	}
	if len(selected) != 3 {
		t.Fatalf("missing interaction migrations: got %d", len(selected))
	}
	if _, err := migration.Apply(context.Background(), db, selected); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestLiveCommentListSyncPreviewAndBatch(t *testing.T) {
	db := commentsLiveDB(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if err := db.Exec(query, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 8, 1, 0, 0, 1_000, time.UTC)
	exec(`INSERT INTO work (id, team_id, operator_id, category_id, media_account_id, platform, platform_account_uid, title, account_name, tags_json) VALUES
		(1, 10, 3, 6, 101, 'baidu', 'uid-1', '爆款作品', '百度账号', '[{"tag":"viral","source":"manual"}]'),
		(2, 10, 3, 6, 102, 'bilibili', 'uid-2', '新作品', 'B 站账号', NULL),
		(3, 10, 4, 6, 103, 'bilibili', 'uid-3', '团队作品', '成员账号', NULL),
		(4, 20, 5, 6, 104, 'baidu', 'uid-4', '其他团队作品', '其他团队账号', NULL),
		(5, 10, 3, 7, 105, 'bilibili', 'uid-5', '未授权作品', '其他类目账号', NULL)`)
	exec(`INSERT INTO work_comment (id, team_id, operator_id, work_id, media_account_id, platform, platform_comment_id, author_name, content, commented_at, reply_status, is_pinned, is_deleted, synced_at) VALUES
		(11, 10, 3, 1, 101, 'baidu', '90011', '甲', '50%_!', ?, 'unreplied', 0, 0, ?),
		(12, 10, 3, 1, 101, 'baidu', '90012', '乙', '置顶', ?, 'replied', 1, 0, ?),
		(13, 10, 3, 1, 101, 'baidu', '90013', '丙', '已删除', ?, 'unreplied', 0, 1, ?),
		(21, 10, 3, 2, 102, 'bilibili', '90021', '丁', '50xyz', ?, 'unreplied', 0, 0, ?),
		(31, 10, 4, 3, 103, 'bilibili', '90031', '戊', '团队成员评论', ?, 'unreplied', 0, 0, ?),
		(41, 20, 5, 4, 104, 'baidu', '90041', '己', '其他团队评论', ?, 'unreplied', 0, 0, ?),
		(51, 10, 3, 5, 105, 'bilibili', '90051', '庚', '未授权评论', ?, 'unreplied', 0, 0, ?)`,
		now, now, now, now, now, now, now.Add(time.Hour), now, now, now, now, now, now, now)
	ctx := context.Background()
	team := identity.TeamID(10)
	actor := identity.PublicUser{ID: 3, TeamID: &team, Status: identity.UserStatusEnabled, Role: identity.RoleOperator, CategoryIDs: []identity.CategoryID{6}}
	senior := actor
	senior.Role = identity.RoleSeniorOperator
	admin := actor
	admin.Role = identity.RoleAdmin
	svc := commentService{repo: commentRepository{db: db}, createTask: CreateTask}

	t.Run("list and preview", func(t *testing.T) {
		for _, tc := range []struct {
			actor identity.PublicUser
			total int64
		}{{actor, 3}, {senior, 4}, {admin, 6}} {
			result, err := svc.list(ctx, tc.actor, commentFilter{page: 1, pageSize: 2})
			if err != nil || result.Total != tc.total || len(result.Items) != 2 || result.Items[0].ID != 11 || result.Items[1].ID != 21 {
				t.Fatalf("scope or default order for %s: %+v, %v", tc.actor.Role, result, err)
			}
		}
		notPinned := false
		result, err := svc.list(ctx, actor, commentFilter{commentScope: commentScope{WorkID: 1, Platform: "baidu", MediaAccountID: 101}, replyStatus: "unreplied", isPinned: &notPinned, keyword: "%_!", commentedFrom: &now, commentedTo: &now, page: 1, pageSize: 20})
		if err != nil || result.Total != 1 || len(result.Items) != 1 || result.Items[0].WorkTitle != "爆款作品" || result.Items[0].AccountName != "百度账号" {
			t.Fatalf("filtered list: %+v, %v", result, err)
		}
		preview, err := svc.preview(ctx, actor, 1)
		if err != nil || preview.Pinned == nil || preview.Pinned.ID != 12 || len(preview.Items) != 1 || preview.Items[0].ID != 11 {
			t.Fatalf("preview: %+v, %v", preview, err)
		}
		if _, err := svc.preview(ctx, actor, 3); !errors.Is(err, ErrInteractionNotFound) {
			t.Fatalf("operator preview of team member's work: %v", err)
		}
		preview, err = svc.preview(ctx, senior, 3)
		if err != nil || preview.Pinned != nil || len(preview.Items) != 1 || preview.Items[0].ID != 31 {
			t.Fatalf("senior team preview: %+v, %v", preview, err)
		}
	})

	t.Run("sync preserves leases and owner scope", func(t *testing.T) {
		initial := now.Add(-time.Hour)
		exec("INSERT INTO publication_profile_use (id,kind) VALUES (123,'comment_sync')")
		exec("INSERT INTO comment_sync (work_id, due_at, requested_at, lease_token, profile_use_id) VALUES (?, ?, ?, ?, ?)", 1, initial, initial, "lease", 123)
		count, err := svc.enqueueSync(ctx, senior, commentScope{}, now)
		if err != nil || count != 2 {
			t.Fatalf("owner enqueue: %d, %v", count, err)
		}
		var row struct {
			DueAt, RequestedAt time.Time
			LeaseToken         string
			ProfileUseID       uint64
		}
		if err := db.Table("comment_sync").Where("work_id = 1").Take(&row).Error; err != nil || !row.DueAt.Equal(initial) || !row.RequestedAt.Equal(now) || row.LeaseToken != "lease" || row.ProfileUseID != 123 {
			t.Fatalf("lease after manual sync: %+v, %v", row, err)
		}
		count, err = svc.enqueueSync(ctx, actor, commentScope{WorkID: 2, Platform: "bilibili", MediaAccountID: 102}, initial)
		if err != nil || count != 1 {
			t.Fatalf("explicit enqueue: %d, %v", count, err)
		}
		if err := db.Table("comment_sync").Where("work_id = 2").Take(&row).Error; err != nil || !row.DueAt.Equal(initial) || !row.RequestedAt.Equal(initial) {
			t.Fatalf("due_at not pulled forward: %+v, %v", row, err)
		}
		if _, err := svc.enqueueSync(ctx, senior, commentScope{WorkID: 3}, now); !errors.Is(err, ErrInteractionNotFound) {
			t.Fatalf("senior sync of team member's work: %v", err)
		}
		if _, err := svc.enqueueSync(ctx, admin, commentScope{}, now); !errors.Is(err, errCommentForbidden) {
			t.Fatalf("admin sync: %v", err)
		}
	})

	t.Run("task creation and replay", func(t *testing.T) {
		input := commentBatchInput{CommentIDs: []string{"21", "11"}, Action: "delete", RequestKey: "delete-request"}
		ids, err := svc.batchAction(ctx, actor, input, now)
		if err != nil || len(ids) != 2 {
			t.Fatalf("create tasks: %v, %v", ids, err)
		}
		var tasks []Task
		if err := db.Order("id").Find(&tasks).Error; err != nil || len(tasks) != 2 || tasks[0].Platform != "baidu" || tasks[1].Platform != "bilibili" || tasks[0].Status != statusQueued || tasks[1].Status != statusQueued {
			t.Fatalf("queued tasks: %+v, %v", tasks, err)
		}
		exec("UPDATE work_comment SET is_deleted = 1 WHERE id IN (11,21)")
		input.CommentIDs = []string{"11", "21"}
		replay, err := svc.batchAction(ctx, actor, input, now.Add(time.Minute))
		if err != nil || !reflect.DeepEqual(replay, ids) {
			t.Fatalf("replay after deletion: %v, %v", replay, err)
		}
		input.CommentIDs = []string{"11"}
		if _, err := svc.batchAction(ctx, actor, input, now); !errors.Is(err, ErrInteractionConflict) {
			t.Fatalf("changed platform set: %v", err)
		}
		input.RequestKey = "new-request"
		if _, err := svc.batchAction(ctx, actor, input, now); !errors.Is(err, ErrInteractionNotFound) {
			t.Fatalf("new delete against deleted comment: %v", err)
		}
		input.CommentIDs = []string{"12", "31"}
		if _, err := svc.batchAction(ctx, senior, input, now); !errors.Is(err, ErrInteractionNotFound) {
			t.Fatalf("senior batch with team member's comment: %v", err)
		}
		var count int64
		if err := db.Model(&Task{}).Count(&count).Error; err != nil || count != 2 {
			t.Fatalf("extra tasks after replay/rejection: %d, %v", count, err)
		}
	})
}
