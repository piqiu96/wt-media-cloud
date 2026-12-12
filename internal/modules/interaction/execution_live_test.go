package interaction

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database/migration"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/localagent"
	publishrepo "github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	work "github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/agenttoken"
	"gorm.io/gorm"
)

func TestLiveInteractionProfileHandoffAndSyncProjection(t *testing.T) {
	db := templateLiveDB(t)
	config.MustInitializeRuntimePaths()

	if err := config.Initialize(); err != nil {
		t.Fatal(err)
	}
	all, err := migration.LoadDir(filepath.Join("..", "..", "..", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migration.Apply(context.Background(), db, all); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if err := db.Connection(func(tx *gorm.DB) error {
		exec := func(query string, args ...any) {
			t.Helper()
			if err := tx.Exec(query, args...).Error; err != nil {
				t.Fatal(err)
			}
		}
		exec("SET FOREIGN_KEY_CHECKS=0")
		exec(`INSERT INTO users (id,username,password_hash,role,status,team_id,bit_main_user_id,created_at,updated_at) VALUES (9,'test-owner','unused','operator','enabled',7,'main-9',?,?)`, now, now)
		exec(`INSERT INTO browser_profiles(id,user_id,team_id,bit_profile_id,bit_main_user_id,bit_user_id,bit_name,bit_seq,enabled,local_state,last_synced_at,created_at,updated_at) VALUES (37,9,7,'profile-37','main-9','test','Test',1,1,'active',?,?,?)`, now, now, now)
		exec(`INSERT INTO media_accounts(id,user_id,team_id,platform,platform_account_id,browser_profile_id,enabled,identification_status,platform_login_status,created_at,updated_at) VALUES (12,9,7,'bilibili','888',37,1,'identified','normal',?,?)`, now, now)
		exec(`INSERT INTO media_account_categories(media_account_id, category_id) VALUES (12,1)`)
		exec(`INSERT INTO work (id,platform,platform_work_id,work_url,platform_account_uid,media_account_id,operator_id,team_id,category_id,publication_id,attempt_id,composite_output_id,title,account_name,cover_resource_path,cover_file_id,video_sha256,published_at,first_observed_at) VALUES
 (1,'bilibili','101','https://www.bilibili.com/video/av101','888',12,9,7,1,200,300,400,'作品一','作者','',1,?,?,?),
 (2,'bilibili','102','https://www.bilibili.com/video/av102','888',12,9,7,1,201,301,401,'作品二','作者','',1,?,?,?)`, strings.Repeat("a", 64), now, now, strings.Repeat("b", 64), now, now)
		exec(`INSERT INTO publication_task (id,team_id,operator_id,platform,category_id,media_account_id,composite_output_id,platform_account_uid,cover_file_id,resource_snapshot_json,content_json,status,created_by,request_key,request_hash,created_at,updated_at,authorized_at) VALUES
 (202,7,9,'bilibili',1,12,402,'888',1,'{"browser_profile_id":"37"}','{}','queued',9,'fixture','0123456789abcdef',?,?,?)`, now, now, now)
		exec("SET FOREIGN_KEY_CHECKS=1")
		exec(`UPDATE publication_admission_cutover SET verified_at=?, verification_reference='isolated test'`, now)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	team := identity.TeamID(7)
	actor := identity.PublicUser{ID: 9, TeamID: &team, Status: identity.UserStatusEnabled, Role: identity.RoleOperator, CategoryIDs: []identity.CategoryID{1}}
	action := func(content string) []Action {
		return []Action{{Step: 1, Action: "first_comment", Params: &ActionParams{Content: content}}}
	}
	input := TaskInput{Name: "两条评论", RequestKey: "one-task", Items: []ItemInput{{WorkID: 1, Actions: action("一")}, {WorkID: 2, Actions: action("二")}}}
	var task Task
	if err := db.Transaction(func(tx *gorm.DB) error { task, err = CreateTask(tx, actor, input, true, now); return err }); err != nil {
		t.Fatal(err)
	}
	claim := func(at time.Time) *taskClaim {
		t.Helper()
		v, err := claimTask(db, actor, "session", []string{"bilibili"}, at)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := claim(now); v != nil {
		t.Fatalf("interaction took queued publication's Profile: %+v", v)
	}
	if err := db.Exec("UPDATE publication_task SET status='cancelled' WHERE id=202").Error; err != nil {
		t.Fatal(err)
	}
	auth := localagent.AgentAuth{Claims: agenttoken.Claims{UserID: 9, SessionID: "old-session"}, User: actor}
	key := strings.Repeat("a", 64)
	admit := func(tx *gorm.DB) (any, uint64, string, error) {
		got, err := claimTask(tx, actor, auth.Claims.SessionID, []string{"bilibili"}, now)
		if err != nil || got == nil {
			return nil, 0, "", err
		}
		return got, got.ItemID, got.LeaseToken, nil
	}
	unreceived, err := claimWithReceipt(db, auth, claimTaskKind, claimOptions{RequestKey: key}, now, admit)
	if err != nil || unreceived == nil {
		t.Fatalf("failed to persist claim: %+v %v", unreceived, err)
	}
	auth.Claims.SessionID = "replacement-session"
	settled, err := claimWithReceipt(db, auth, claimTaskKind, claimOptions{RequestKey: key, SettleUnreceived: true}, now, nil)
	if err != nil || settled == nil {
		t.Fatalf("failed to reconcile unreceived claim after session change: %+v %v", settled, err)
	}
	if result, err := claimWithReceipt(db, auth, claimTaskKind, claimOptions{RequestKey: key}, now, admit); err != nil || result != nil {
		t.Fatalf("settled key dispatched again: %+v %v", result, err)
	}

	first := claim(now)
	if first == nil || first.ItemID != task.Items[0].ID {
		t.Fatalf("missing first item: %+v", first)
	}
	if ok, err := authorizeScene(db, actor, "session", task.ID, first.ItemID, first.LeaseToken, []string{"bilibili"}, now); err != nil || !ok {
		t.Fatalf("scene gate: %t %v", ok, err)
	}

	if v := claim(now); v != nil {
		t.Fatalf("a new key read an active lease: %+v", v)
	}
	if v, err := claimAccountCommentSync(db, actor, []string{"bilibili"}, now); err != nil || v != nil {
		t.Fatalf("unrequested comment sync should stay idle: %+v %v", v, err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, e := publishrepo.ReserveInteractionProfile(tx, 9, 200, "main-9", "profile-37", "comment_sync", 10, now)
		return e
	}); !errors.Is(err, publishrepo.ErrProfileUse) {
		t.Fatalf("second holder: %v", err)
	}
	running := taskReport{LeaseToken: first.LeaseToken, Status: statusRunning, StepResults: []StepResult{}}
	for _, tc := range []struct {
		session string
		allowed bool
	}{{"replacement-session", false}, {"session", true}} {
		ack, err := reportTask(db, 9, task.ID, first.ItemID, running, actor, now, tc.session, []string{"bilibili"})
		if err != nil || ack.CanExecute == nil || *ack.CanExecute != tc.allowed {
			t.Fatalf("can_execute for %s: %+v %v", tc.session, ack, err)
		}
	}

	terminal := taskReport{LeaseToken: first.LeaseToken, Status: statusCompleted, StepResults: []StepResult{{Step: 1, Status: statusCompleted, PlatformCommentID: "777"}}}
	ack, err := reportTask(db, 9, task.ID, first.ItemID, terminal, actor, now, "session", []string{"bilibili"})
	if err != nil || ack.Next == nil || ack.Next.ItemID != task.Items[1].ID {
		t.Fatalf("same-window grant: %+v %v", ack, err)
	}
	replay, err := reportTask(db, 9, task.ID, first.ItemID, terminal, actor, now, "session", []string{"bilibili"})
	if err != nil || replay.Next == nil || replay.Next.LeaseToken != ack.Next.LeaseToken {
		t.Fatalf("handoff replay: %+v %v", replay, err)
	}
	terminal.SceneClosed = true
	if _, err := reportTask(db, 9, task.ID, first.ItemID, terminal, actor, now, "session", []string{"bilibili"}); err != nil {
		t.Fatal(err)
	}
	if v := claim(now); v != nil {
		t.Fatalf("cooldown was not enforced: %+v", v)
	}
	later := now.Add(time.Minute)
	second := claim(later)
	if second == nil || second.ItemID != task.Items[1].ID || second.LeaseToken == ack.Next.LeaseToken {
		t.Fatalf("successor not recovered: %+v", second)
	}
	if ok, err := authorizeScene(db, actor, "session", task.ID, second.ItemID, second.LeaseToken, []string{"bilibili"}, later); err != nil || !ok {
		t.Fatalf("scene gate for successor: %t %v", ok, err)
	}

	human := taskReport{LeaseToken: second.LeaseToken, Status: statusHuman, StepResults: []StepResult{}, FailureCode: "awaiting_human"}
	if _, err := reportTask(db, 9, task.ID, second.ItemID, human, actor, later, "session", []string{"bilibili"}); err != nil {
		t.Fatal(err)
	}
	paused, err := readTask(db, actor, task.ID, false)
	if err != nil || paused.Status != statusHuman || !paused.Items[1].HumanSceneOpen {
		t.Fatalf("open human scene: %+v %v", paused, err)
	}
	resuming := taskReport{LeaseToken: second.LeaseToken, Status: statusRunning, StepResults: []StepResult{}}
	resumed, err := reportTask(db, 9, task.ID, second.ItemID, resuming, actor, later, "session", []string{"bilibili"})
	if err != nil || resumed.CanExecute == nil || !*resumed.CanExecute {
		t.Fatalf("resume denied: %+v %v", resumed, err)
	}

	report := taskReport{LeaseToken: second.LeaseToken, Status: statusCompleted, SceneClosed: true, StepResults: []StepResult{{Step: 1, Status: statusCompleted, PlatformCommentID: "778"}}}
	if _, err := reportTask(db, 9, task.ID, second.ItemID, report, actor, later, "session", []string{"bilibili"}); err != nil {
		t.Fatal(err)
	}
	finished, err := readTask(db, actor, task.ID, false)
	if err != nil || finished.Status != statusCompleted || finished.CompletedCount != 2 {
		t.Fatalf("task summary: %+v %v", finished, err)
	}
	if err := db.Exec(`UPDATE work_comment SET is_pinned=1 WHERE work_id=1`).Error; err != nil {
		t.Fatal(err)
	}
	if res, err := (commentRepository{db: db}).enqueueSync(context.Background(), actor, commentScope{WorkID: 1}, nil, later); err != nil || res.QueuedCount != 1 {
		t.Fatalf("enqueue account comment sync: %+v %v", res, err)
	}
	sync, err := claimAccountCommentSync(db, actor, []string{"bilibili"}, later)
	if err != nil || sync == nil || sync.Mode != "account_page" || sync.MediaAccountID != 5 {
		t.Fatalf("sync claim: %+v %v", sync, err)
	}
	comments := []syncComment{{PlatformCommentID: "777", AuthorName: "作者", Content: "一", CommentedAt: now, ReplyStatus: "ignored"}, {PlatformCommentID: "779", AuthorName: "观众", Content: "问题", CommentedAt: now, ReplyStatus: "unreplied"}}
	if err := reportAccountCommentSync(db, 9, sync.MediaAccountID, accountCommentReport{LeaseToken: sync.LeaseToken, WorkBatches: []accountCommentBatch{{WorkID: 1, Complete: true, Comments: comments}}}, later); err != nil {
		t.Fatal(err)
	}
	projection, err := work.ReadInteractionWork(db, actor, 1, false)
	if err != nil || projection.CommentCount != 2 || projection.UnreadCommentCount != 1 || projection.HasPinnedComment || projection.PinnedCommentSummary != "" {
		t.Fatalf("projection: %+v %v", projection, err)
	}

	mixedAt := later.Add(5 * time.Second)
	if err := db.Transaction(func(tx *gorm.DB) error {
		var e error
		input.RequestKey = "mixed-task"
		task, e = CreateTask(tx, actor, input, true, mixedAt)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	one := claim(mixedAt)
	if one == nil {
		t.Fatal("missing mixed task claim")
	}
	unknown := taskReport{LeaseToken: one.LeaseToken, Status: statusUncertain, StepResults: []StepResult{{Step: 1, Status: statusUncertain}}, SceneClosed: true}
	if _, err := reportTask(db, 9, task.ID, one.ItemID, unknown, actor, mixedAt, "session", []string{"bilibili"}); err != nil {
		t.Fatal(err)
	}
	afterCooldown := mixedAt.Add(time.Minute)
	two := claim(afterCooldown)
	if two == nil || two.ItemID != task.Items[1].ID {
		t.Fatalf("uncertain sibling blocked queued item: %+v", two)
	}
	failed := taskReport{LeaseToken: two.LeaseToken, Status: statusFailed, StepResults: []StepResult{}, SceneClosed: true, FailureCode: "platform_action_failed"}
	if _, err := reportTask(db, 9, task.ID, two.ItemID, failed, actor, afterCooldown, "session", []string{"bilibili"}); err != nil {
		t.Fatal(err)
	}
	failedTask, err := readTask(db, actor, task.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		_, e := mutateTask(tx, actor, task.ID, two.ItemID, failedTask.Revision, "retry", afterCooldown)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	if got := claim(afterCooldown); got == nil || got.ItemID != two.ItemID {
		t.Fatalf("uncertain sibling blocked retry: %+v", got)
	}

	expiredAt := afterCooldown.Add(2 * time.Minute)
	if err := reconcileUnopened(db, expiredAt); err != nil {
		t.Fatal(err)
	}
	replacement := claim(expiredAt)
	if replacement == nil || replacement.ItemID != two.ItemID {
		t.Fatalf("unopened claim stranded after journal loss: %+v", replacement)
	}
	failed.LeaseToken = replacement.LeaseToken
	if _, err := reportTask(db, 9, task.ID, two.ItemID, failed, actor, expiredAt, "session", []string{"bilibili"}); err != nil {
		t.Fatal(err)
	}

	t.Run("account comment sync enforces cooldown and reconciles complete snapshot", func(t *testing.T) {
		start := expiredAt.Add(10 * time.Minute)
		if res, err := (commentRepository{db: db}).enqueueSync(context.Background(), actor, commentScope{WorkID: 1}, []uint64{1}, start); err != nil || res.QueuedCount != 1 {
			t.Fatalf("manual sync for older work: %+v %v", res, err)
		}
		parent := syncComment{PlatformCommentID: "779", AuthorName: "观众", Content: "问题", CommentedAt: now, ReplyStatus: "replied"}
		reply := syncComment{PlatformCommentID: "780", AuthorName: "作者", Content: "回复", CommentedAt: now, ReplyStatus: "ignored", ExtraJSON: []byte(`{"parent_comment_id":"779"}`)}
		other := syncComment{PlatformCommentID: "777", AuthorName: "作者", Content: "一", CommentedAt: now, ReplyStatus: "ignored", IsPinned: true}
		lease, err := claimAccountCommentSync(db, actor, []string{"bilibili"}, start)
		if err != nil || lease == nil || len(lease.RequestedWorkIDs) != 1 || lease.RequestedWorkIDs[0] != "1" {
			t.Fatalf("claim with requested_work_ids: %+v %v", lease, err)
		}
		if err := reportAccountCommentSync(db, 9, lease.MediaAccountID, accountCommentReport{LeaseToken: lease.LeaseToken, WorkBatches: []accountCommentBatch{{WorkID: 1, Complete: true, Comments: []syncComment{parent, reply, other}}}}, start); err != nil {
			t.Fatal(err)
		}
		// 3 分钟冷却期内手动再次触发会被 Cloud 硬拦截。
		if res, err := (commentRepository{db: db}).enqueueSync(context.Background(), actor, commentScope{WorkID: 1}, nil, start.Add(time.Minute)); err != nil || res.QueuedCount != 0 || len(res.CooldownAccountIDs) != 1 {
			t.Fatalf("expected cooldown rejection: %+v %v", res, err)
		}
		// 超过冷却后不自动触发后台轮询，需再次显式入队。
		if got, err := claimAccountCommentSync(db, actor, []string{"bilibili"}, start.Add(5*time.Hour)); err != nil || got != nil {
			t.Fatalf("unexpected background comment claim: %+v %v", got, err)
		}
	})

	t.Run("blocked claim window cannot starve a later due item", func(t *testing.T) {
		at := expiredAt.Add(time.Minute)
		blocked := Task{TeamID: team, OperatorID: actor.ID, Platform: "bilibili", Name: "不可用目标", Status: statusQueued, TotalCount: 100, RequestKey: "blocked-window", CreatedAt: at, UpdatedAt: at}
		if err := db.Create(&blocked).Error; err != nil {
			t.Fatal(err)
		}
		items := make([]TaskItem, 100)
		for i := range items {
			items[i] = TaskItem{TaskID: blocked.ID, ItemOrder: uint(i + 1), WorkID: 1, MediaAccountID: 12, PlatformAccountUID: "999", Actions: action("不可用"), StepResults: []StepResult{}, Status: statusQueued}
		}
		if err := db.Create(&items).Error; err != nil {
			t.Fatal(err)
		}
		var ready Task
		if err := db.Transaction(func(tx *gorm.DB) error {
			var e error
			ready, e = CreateTask(tx, actor, TaskInput{Name: "可执行任务", RequestKey: "ready-after-blocked", Items: []ItemInput{{WorkID: 1, Actions: action("可执行")}}}, true, at)
			return e
		}); err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&TaskItem{}).Where("id=?", ready.Items[0].ID).Update("not_before", at).Error; err != nil {
			t.Fatal(err)
		}
		if got := claim(at); got != nil {
			t.Fatalf("expected one bounded scan of blocked items, got %+v", got)
		}
		if got := claim(at.Add(2 * time.Minute)); got == nil || got.ItemID != ready.Items[0].ID {
			t.Fatalf("later due item starved: %+v", got)
		}
		var deferred int64
		if err := db.Model(&TaskItem{}).Where("task_id=? AND status=? AND attempt_count=0 AND not_before>?", blocked.ID, statusQueued, at).Count(&deferred).Error; err != nil || deferred != 100 {
			t.Fatalf("blocked claims must only defer queued items, got %d: %v", deferred, err)
		}
	})

}
