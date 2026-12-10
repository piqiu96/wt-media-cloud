package interaction

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	workmodel "github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	work "github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	statusPending   = "pending"
	statusQueued    = "queued"
	statusRunning   = "running"
	statusHuman     = "awaiting_human"
	statusCompleted = "completed"
	statusPartial   = "partial_completed"
	statusFailed    = "failed"
	statusCancelled = "cancelled"
	statusUncertain = "uncertain"
	statusAbandoned = "abandoned"
)

type Task struct {
	ID              uint64          `json:"id,string"`
	TeamID          identity.TeamID `json:"team_id,string"`
	OperatorID      identity.UserID `json:"operator_id,string"`
	Platform        string          `json:"platform"`
	Name                string          `json:"name"`
	IntervalSeconds     uint            `json:"interval_seconds"`
	StepIntervalSeconds uint            `json:"step_interval_seconds"`
	TotalCount          uint            `json:"total_count"`
	CompletedCount  uint            `json:"completed_count"`
	FailedCount     uint            `json:"failed_count"`
	Status          string          `json:"status"`
	RequestKey      string          `json:"-"`
	RequestHash     string          `json:"-"`
	Revision        uint64          `json:"revision"`
	StartedAt       *time.Time      `json:"started_at"`
	FinishedAt      *time.Time      `json:"finished_at"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
	Items           []TaskItem      `gorm:"-" json:"items,omitempty"`
}

func (Task) TableName() string { return "interaction_task" }

type TaskItem struct {
	ID                 uint64       `json:"id,string"`
	TaskID             uint64       `json:"-"`
	ItemOrder          uint         `json:"item_order"`
	WorkID             uint64       `json:"work_id,string"`
	MediaAccountID     uint64       `json:"media_account_id,string"`
	PlatformAccountUID string       `json:"-"`
	TargetCommentID    *uint64      `json:"target_comment_id,string,omitempty"`
	Actions             []Action     `gorm:"column:actions_json;serializer:json" json:"actions"`
	StepIntervalSeconds *uint        `json:"step_interval_seconds,omitempty"`
	StepResults         []StepResult `gorm:"column:step_results_json;serializer:json" json:"step_results"`
	Status             string       `json:"status"`
	AttemptCount       uint         `json:"attempt_count"`
	FailureCode        string       `json:"failure_code"`
	FailureMessage     string       `json:"failure_message"`
	ProfileUseID       *uint64      `json:"-"`
	AgentSessionID     *string      `json:"-"`
	LeaseToken         *string      `json:"-"`
	ReportHash         *string      `json:"-"`
	SuccessorItemID    *uint64      `json:"-"`
	HumanSceneOpen     bool         `gorm:"-" json:"human_scene_open"`
	NotBefore          *time.Time   `json:"-"`
	FinishedAt         *time.Time   `json:"finished_at"`
}

func (TaskItem) TableName() string { return "interaction_task_item" }

type StepResult struct {
	Step              int        `json:"step"`
	Status            string     `json:"status"`
	PlatformCommentID string     `json:"platform_comment_id,omitempty"`
	FinishedAt        *time.Time `json:"finished_at,omitempty"`
	ErrorCode         string     `json:"error_code,omitempty"`
	ErrorMessage      string     `json:"error_message,omitempty"`
}

type TaskInput struct {
	Name                string      `json:"name"`
	IntervalSeconds     *uint       `json:"interval_seconds"`
	StepIntervalSeconds *uint       `json:"step_interval_seconds"`
	RequestKey          string      `json:"request_key"`
	Revision            uint64      `json:"revision"`
	Items               []ItemInput `json:"items"`
}

type ItemInput struct {
	WorkID              uint64   `json:"work_id,string"`
	StepIntervalSeconds *uint    `json:"step_interval_seconds,omitempty"`
	Actions             []Action `json:"actions"`
}

func canExecute(actor identity.PublicUser) bool {
	return actor.ID > 0 && actor.Status == identity.UserStatusEnabled && actor.TeamID != nil &&
		(actor.Role == identity.RoleOperator || actor.Role == identity.RoleSeniorOperator)
}

func ownerWork(actor identity.PublicUser, target workmodel.Work) bool {
	return canExecute(actor) && target.OperatorID == int64(actor.ID) && target.TeamID == int64(*actor.TeamID) && work.CanRead(actor, target)
}

func wrapState(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) || errors.Is(err, work.ErrNotFound) {
		return ErrInteractionNotFound
	}
	return err
}

func taskReadScope(tx *gorm.DB, actor identity.PublicUser) *gorm.DB {
	q := tx.Model(&Task{})
	if actor.Status != identity.UserStatusEnabled || actor.ID <= 0 {
		return q.Where("1=0")
	}
	if actor.Role == identity.RoleAdmin {
		return q
	}
	if !canExecute(actor) || len(actor.CategoryIDs) == 0 {
		return q.Where("1=0")
	}
	q = q.Where("team_id=?", *actor.TeamID)
	if actor.Role == identity.RoleOperator {
		q = q.Where("operator_id=?", actor.ID)
	}
	return q.Where(`NOT EXISTS (SELECT 1 FROM interaction_task_item i JOIN work w ON w.id=i.work_id WHERE i.task_id=interaction_task.id AND w.category_id NOT IN ?)`, actor.CategoryIDs)
}

func readTask(tx *gorm.DB, actor identity.PublicUser, id uint64, locked bool) (Task, error) {
	var task Task
	q := taskReadScope(tx, actor).Where("id=?", id)
	if locked {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.Take(&task).Error; err != nil {
		return task, wrapState(err)
	}
	err := tx.Where("task_id=?", id).Order("item_order").Find(&task.Items).Error
	for i := range task.Items {
		item := &task.Items[i]
		item.HumanSceneOpen = item.Status == statusHuman && item.ProfileUseID != nil
	}
	return task, err
}

func hashValue(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(fmt.Sprintf("invalid internal interaction value: %T", value))
	}
	hash := sha256.Sum256(encoded)
	return hex.EncodeToString(hash[:])
}

func prepareTask(tx *gorm.DB, actor identity.PublicUser, input *TaskInput) (string, []TaskItem, error) {
	if !canExecute(actor) {
		return "", nil, ErrInteractionNotFound
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || !utf8.ValidString(input.Name) || utf8.RuneCountInString(input.Name) > 160 || len(input.Items) < 1 || len(input.Items) > 100 {
		return "", nil, ErrInteractionInvalid
	}
	if input.IntervalSeconds == nil {
		interval := uint(10)
		input.IntervalSeconds = &interval
	}
	if input.StepIntervalSeconds == nil {
		stepInterval := uint(3)
		input.StepIntervalSeconds = &stepInterval
	}
	if *input.IntervalSeconds > 600 || *input.StepIntervalSeconds > 600 {
		return "", nil, ErrInteractionInvalid
	}
	items := make([]TaskItem, 0, len(input.Items))
	var platform string
	marks := map[uint64]map[string]bool{}
	for _, in := range input.Items {
		target, err := work.ReadInteractionWork(tx, actor, in.WorkID, false)
		if err != nil {
			return "", nil, wrapState(err)
		}
		if !ownerWork(actor, target) {
			return "", nil, ErrInteractionNotFound
		}
		if platform != "" && platform != target.Platform {
			return "", nil, ErrInteractionInvalid
		}
		platform = target.Platform
		if in.StepIntervalSeconds != nil && *in.StepIntervalSeconds > 600 {
			return "", nil, ErrInteractionInvalid
		}
		if err := prepareActions(platform, in.Actions); err != nil {
			return "", nil, err
		}
		item := TaskItem{ItemOrder: uint(len(items) + 1), WorkID: target.ID, MediaAccountID: target.MediaAccountID, PlatformAccountUID: target.PlatformAccountUID,
			Actions: in.Actions, StepIntervalSeconds: in.StepIntervalSeconds, StepResults: []StepResult{}, Status: statusPending}
		if marks[target.ID] == nil {
			marks[target.ID] = map[string]bool{}
		}
		for _, action := range in.Actions {
			if action.Action == "like" || action.Action == "favorite" || action.Action == "first_comment" {
				if marks[target.ID][action.Action] {
					return "", nil, ErrInteractionInvalid
				}
				marks[target.ID][action.Action] = true
			}
			if action.Params == nil || action.Params.TargetCommentID == "" {
				continue
			}
			var comment struct{ ID uint64 }
			err = tx.Table("work_comment").Select("id").Where("work_id=? AND platform_comment_id=? AND is_deleted=0", target.ID, action.Params.TargetCommentID).Take(&comment).Error
			if err != nil {
				return "", nil, wrapState(err)
			}
			if item.TargetCommentID == nil {
				item.TargetCommentID = &comment.ID
			}
		}
		items = append(items, item)
	}
	return platform, items, nil
}

func CreateTask(tx *gorm.DB, actor identity.PublicUser, input TaskInput, start bool, now time.Time) (Task, error) {
	var task Task
	if !validPlatformID(input.RequestKey) || len(input.RequestKey) > 64 || input.Revision != 0 {
		return task, ErrInteractionInvalid
	}
	if !canExecute(actor) {
		return task, ErrInteractionNotFound
	}
	inputHash := hashValue(struct {
		Input TaskInput
		Start bool
	}{input, start})
	prior := tx.Where("operator_id=? AND request_key=?", actor.ID, input.RequestKey)
	readPrior := func() (Task, error) {
		var existing Task
		if err := prior.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&existing).Error; err != nil {
			return task, err
		}
		if existing.RequestHash != inputHash {
			return task, ErrInteractionConflict
		}
		return readTask(tx, actor, existing.ID, false)
	}
	if existing, err := readPrior(); !errors.Is(err, gorm.ErrRecordNotFound) {
		return existing, err
	}
	platform, items, err := prepareTask(tx, actor, &input)
	if err != nil {
		return task, err
	}
	task = Task{TeamID: *actor.TeamID, OperatorID: actor.ID, Platform: platform, Name: input.Name,
		IntervalSeconds: *input.IntervalSeconds, StepIntervalSeconds: *input.StepIntervalSeconds, TotalCount: uint(len(items)), RequestKey: input.RequestKey, RequestHash: inputHash,
		Revision: 1, Status: statusPending, CreatedAt: now, UpdatedAt: now}
	if start {
		task.Status = statusQueued
	}
	if err := tx.Create(&task).Error; err != nil {
		var duplicate *mysql.MySQLError
		if errors.As(err, &duplicate) && duplicate.Number == 1062 {
			return readPrior()
		}
		return task, err
	}
	for index := range items {
		items[index].TaskID = task.ID
		items[index].Status = task.Status
	}
	if err := tx.Create(&items).Error; err != nil {
		return task, err
	}
	task.Items = items
	return task, auditInteraction(tx, actor.ID, "create", task.ID, 0, task.Status, now)
}

func editTask(tx *gorm.DB, actor identity.PublicUser, id uint64, input TaskInput, now time.Time) (Task, error) {
	task, err := mutableTask(tx, actor, id, input.Revision)
	if err != nil {
		return task, err
	}
	if task.Status != statusPending {
		return task, ErrInteractionConflict
	}
	platform, items, err := prepareTask(tx, actor, &input)
	if err != nil {
		return task, err
	}
	if err = tx.Where("task_id=?", task.ID).Delete(&TaskItem{}).Error; err != nil {
		return task, err
	}
	for i := range items {
		items[i].TaskID = task.ID
	}
	if err = tx.Create(&items).Error; err != nil {
		return task, err
	}
	if err = tx.Model(&task).Updates(map[string]any{"name": input.Name, "platform": platform,
		"interval_seconds": *input.IntervalSeconds, "step_interval_seconds": *input.StepIntervalSeconds, "total_count": len(items), "revision": task.Revision + 1, "updated_at": now}).Error; err != nil {
		return task, err
	}
	if err := auditInteraction(tx, actor.ID, "edit", task.ID, 0, task.Status, now); err != nil {
		return task, err
	}
	return readTask(tx, actor, task.ID, false)
}

func mutableTask(tx *gorm.DB, actor identity.PublicUser, id, revision uint64) (Task, error) {
	task, err := readTask(tx, actor, id, true)
	if err != nil {
		return task, err
	}
	if !canExecute(actor) || actor.ID != task.OperatorID || *actor.TeamID != task.TeamID {
		return task, ErrInteractionNotFound
	}
	if revision != task.Revision {
		return task, ErrInteractionConflict
	}
	return task, nil
}

func mutateTask(tx *gorm.DB, actor identity.PublicUser, id, itemID, revision uint64, operation string, now time.Time) (Task, error) {
	task, err := mutableTask(tx, actor, id, revision)
	if err != nil {
		return task, err
	}
	switch operation {
	case "start", "cancel":
		if task.Status != statusPending && (operation != "cancel" || task.Status != statusQueued) {
			return task, ErrInteractionConflict
		}
		if operation == "cancel" {
			for _, item := range task.Items {
				if item.AttemptCount != 0 {
					return task, ErrInteractionConflict
				}
			}
		}
		status := statusQueued
		var finished *time.Time
		if operation == "cancel" {
			status, finished = statusCancelled, &now
		}
		if err := tx.Model(&TaskItem{}).Where("task_id=?", id).Update("status", status).Error; err != nil {
			return task, err
		}
		if err := tx.Model(&task).Updates(map[string]any{"status": status, "revision": task.Revision + 1, "updated_at": now, "finished_at": finished}).Error; err != nil {
			return task, err
		}
	case "retry", "abandon":
		var item TaskItem
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND task_id=?", itemID, id).Take(&item).Error; err != nil {
			return task, wrapState(err)
		}
		if item.ProfileUseID != nil || item.Status != statusFailed && item.Status != statusHuman && !(operation == "abandon" && item.Status == statusUncertain) {
			return task, ErrInteractionConflict
		}
		status := statusAbandoned
		updates := map[string]any{"status": status, "finished_at": now}
		if operation == "retry" {
			updates = map[string]any{"status": statusQueued, "finished_at": nil, "not_before": nil, "failure_code": "", "failure_message": ""}
		}
		if err := tx.Model(&item).Updates(updates).Error; err != nil {
			return task, err
		}
		if err := summarizeTask(tx, task, now); err != nil {
			return task, err
		}
	default:
		return task, ErrInteractionInvalid
	}
	updated, err := readTask(tx, actor, id, false)
	if err != nil {
		return task, err
	}
	return updated, auditInteraction(tx, actor.ID, operation, id, itemID, updated.Status, now)
}

func summarizeTask(tx *gorm.DB, task Task, now time.Time) error {
	var statuses []string
	if err := tx.Model(&TaskItem{}).Where("task_id=?", task.ID).Pluck("status", &statuses).Error; err != nil {
		return err
	}
	counts := map[string]uint{}
	for _, status := range statuses {
		counts[status]++
	}
	status := statusFailed
	var finished *time.Time
	switch {
	case counts[statusRunning] > 0:
		status = statusRunning
	case counts[statusHuman]+counts[statusUncertain] > 0:
		status = statusHuman
	case counts[statusQueued] > 0:
		status = statusQueued
	case counts[statusCompleted] == task.TotalCount:
		status, finished = statusCompleted, &now
	case counts[statusCompleted] > 0:
		status, finished = statusPartial, &now
	default:
		finished = &now
	}
	return tx.Model(&task).Updates(map[string]any{"status": status, "completed_count": counts[statusCompleted],
		"failed_count": counts[statusFailed] + counts[statusAbandoned], "revision": task.Revision + 1, "finished_at": finished, "updated_at": now}).Error
}
