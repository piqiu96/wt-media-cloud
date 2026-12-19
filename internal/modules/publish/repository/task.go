package repository

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-sql-driver/mysql"
	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"github.com/wt-media/wt-media-cloud/internal/shared/id"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"slices"
	"strconv"
	"time"
)

var (
	ErrNotFound = errors.New("publication not found")
	ErrConflict = errors.New("publication changed")
	ErrOccupied = errors.New("output already occupied")
)

type ConflictError struct {
	TaskID   uint64 `json:"task_id,string"`
	Revision uint64 `json:"current_revision,string"`
}

func (e *ConflictError) Error() string { return ErrConflict.Error() }
func (e *ConflictError) Unwrap() error { return ErrConflict }

type Filter struct {
	Actor                      identity.PublicUser
	Page, PageSize             int
	Search, Status             string
	Platform                   string
	CategoryID                 int64
	CreatedFrom, CreatedBefore *time.Time
}
type Store struct {
	PlanClock    func() time.Time
	DB           *gorm.DB
	LockFiles    func(*gorm.DB, []int64) error
	ReplaceCover func(*gorm.DB, filemodel.File, filemodel.File) (filemodel.File, error)
}

func missing(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

// cancellationProjection is an advisory read model. Commands recheck under the
// same revision fence used to issue the one-time submission permission.
const cancellationProjection = `publication_task.*, (cancel_requested_at IS NULL AND (
 (status IN ('pending','queued') AND current_attempt_id IS NULL) OR
 (status='failed' AND platform_submission_id IS NULL AND work_id IS NULL) OR
 (status='running' AND EXISTS (SELECT 1 FROM publication_attempt AS active_attempt
 WHERE active_attempt.id=publication_task.current_attempt_id
 AND active_attempt.publication_id=publication_task.id
 AND active_attempt.executor_user_id=publication_task.operator_id
 AND active_attempt.status='running' AND active_attempt.submit_started_at IS NULL
 AND active_attempt.result_hash IS NULL AND active_attempt.resolved_at IS NULL)))) AS can_cancel,
 (SELECT a.stage FROM publication_attempt a WHERE a.id=publication_task.current_attempt_id
 AND a.publication_id=publication_task.id) AS execution_stage`

func (s Store) ByRequest(actor int64, key string) (model.Task, error) {
	var v model.Task
	err := s.DB.Select(cancellationProjection).Where("created_by=? AND request_key=?", actor, key).First(&v).Error
	return v, missing(err)
}
func (s Store) Get(id uint64) (model.Task, error) {
	var v model.Task
	if err := s.DB.Select(cancellationProjection).First(&v, id).Error; err != nil {
		return v, missing(err)
	}
	tasks := []model.Task{v}
	err := s.populateTaskReadState(tasks)
	return tasks[0], err
}
func (s Store) Create(v model.Task) (model.Task, error) {
	err := currentTransaction(s.DB, func(tx *gorm.DB) error {
		if s.LockFiles == nil {
			return errors.New("file reference locking unavailable")
		}
		ids := taskCoverIDs(v)
		if err := s.LockFiles(tx, ids); err != nil {
			return err
		}
		if err := checkCoverSnapshot(tx, v, ids); err != nil {
			return err
		}
		if err := acquireReservation(tx, batchReservation{Platform: v.Platform, CompositeOutputID: v.CompositeOutputID, CreatedAt: v.CreatedAt}); err != nil {
			return err
		}
		if err := tx.Create(&v).Error; err != nil {
			return err
		}
		if err := tx.Where("batch_id IS NULL AND platform=? AND composite_output_id=?", v.Platform, v.CompositeOutputID).Delete(&batchReservation{}).Error; err != nil {
			return err
		}
		return audit(tx, v.CreatedBy, v.ID, "publication.create", v.Revision)
	})
	if err != nil {
		var duplicate *mysql.MySQLError
		if errors.As(err, &duplicate) && duplicate.Number == 1452 {
			return model.Task{}, ErrConflict
		}
		if errors.As(err, &duplicate) && duplicate.Number == 1062 {
			if prior, e := s.ByRequest(v.CreatedBy, v.RequestKey); e == nil {
				if prior.RequestHash == v.RequestHash {
					return prior, nil
				}
				return model.Task{}, ErrConflict
			}
			return model.Task{}, ErrOccupied
		}
	}
	return v, err
}
func (s Store) Edit(v model.Task, revision uint64) (model.Task, error) {
	err := currentTransaction(s.DB, func(tx *gorm.DB) error {
		if s.LockFiles == nil {
			return errors.New("file reference locking unavailable")
		}
		parent, err := lockTaskBatch(tx, v)
		if err != nil {
			return err
		}
		if stoppedParent(parent) {
			return ErrParentBlocked
		}
		var old model.Task
		if err := tx.First(&old, v.ID).Error; err != nil {
			return missing(err)
		}
		conflict := &ConflictError{TaskID: old.ID, Revision: old.Revision}
		if old.Revision != revision || old.CancelRequestedAt != nil {
			return conflict
		}
		switch {
		case old.Status == model.StatusPending && old.CurrentAttemptID == nil && old.AuthorizedAt == nil:
		case failedEditCandidate(old):
			var attempt model.Attempt
			if err := tx.First(&attempt, *old.CurrentAttemptID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return conflict
				}
				return err
			}
			if !safeFailedAttempt(old, attempt) {
				return conflict
			}
		default:
			return conflict
		}
		// Existing references already prevent deletion. Lock only newly selected
		// files so independent edits do not serialize on an unchanged cover.
		ids := []int64{}
		for _, source := range cropSourceIDs(v.Content) {
			if !slices.Contains(taskCoverIDs(old), source) {
				ids = append(ids, source)
			}
		}
		if v.CoverFileID != old.CoverFileID {
			ids = append(ids, v.CoverFileID)
		}
		if v.Content.PortraitCoverFileID != old.Content.PortraitCoverFileID {
			ids = append(ids, v.Content.PortraitCoverFileID)
		}
		if v.Content.SpaceCoverFileID > 0 && v.Content.SpaceCoverFileID != old.Content.SpaceCoverFileID {
			ids = append(ids, v.Content.SpaceCoverFileID)
		}
		if s.ReplaceCover != nil && old.CurrentAttemptID == nil && len(ids) > 0 {
			if err := lockCoverCandidates(tx, taskCoverIDs(old), ids); err != nil {
				return err
			}
		}
		if err := s.LockFiles(tx, ids); err != nil {
			return err
		}
		if err := checkCoverSnapshot(tx, v, ids); err != nil {
			return err
		}
		if s.ReplaceCover != nil && old.CurrentAttemptID == nil && len(ids) > 0 {
			if err := s.keepTaskCoverIDs(tx, old, &v); err != nil {
				return err
			}
		}
		updates := map[string]any{"content_json": mustJSON(v.Content), "resource_snapshot_json": string(v.ResourceSnapshot), "cover_file_id": v.CoverFileID, "updated_at": time.Now().UTC()}
		if old.Status == model.StatusPending || old.Status == model.StatusFailed {
			updates["not_before"] = v.NotBefore
			updates["scheduled_publish_at"] = v.ScheduledPublishAt
		}
		if err := updateTask(tx, old, updates); err != nil {
			return err
		}
		return audit(tx, v.AuditActor, v.ID, "publication.edit", revision+1)
	})
	if err != nil {
		return model.Task{}, err
	}
	return s.Get(v.ID)
}
func (s Store) query(f Filter) *gorm.DB {
	q := s.DB.Model(&model.Task{})
	a := f.Actor
	if a.Role != identity.RoleAdmin {
		if a.Role == identity.RoleSeniorOperator && a.TeamID != nil {
			q = q.Where("team_id=?", *a.TeamID)
		} else {
			q = q.Where("operator_id=?", a.ID)
		}
		q = q.Where("category_id IN ?", a.CategoryIDs)
	}
	if f.Platform != "" {
		q = q.Where("platform=?", f.Platform)
	}
	if f.CategoryID > 0 {
		q = q.Where("category_id=?", f.CategoryID)
	}
	if f.CreatedFrom != nil {
		q = q.Where("created_at>=?", *f.CreatedFrom)
	}
	if f.CreatedBefore != nil {
		q = q.Where("created_at<?", *f.CreatedBefore)
	}
	if f.Status != "" {
		q = q.Where("status=?", f.Status)
	}
	if f.Search != "" {
		q = q.Where("CAST(id AS CHAR)=? OR JSON_UNQUOTE(JSON_EXTRACT(content_json,'$.description')) LIKE ? OR (platform='bilibili' AND JSON_UNQUOTE(JSON_EXTRACT(content_json,'$.title')) LIKE ?)", f.Search, "%"+f.Search+"%", "%"+f.Search+"%")
	}
	return q
}
func (s Store) Summary(f Filter) (map[string]int64, error) {
	f.Status = ""
	var rows []struct {
		Status model.Status
		Count  int64
	}
	if err := s.query(f).Select("status,COUNT(*) AS count").Group("status").Scan(&rows).Error; err != nil {
		return nil, err
	}
	counts := map[string]int64{"all": 0, string(model.StatusFailed): 0, string(model.StatusRunning): 0, string(model.StatusUncertain): 0}
	for _, row := range rows {
		counts[string(row.Status)] = row.Count
		counts["all"] += row.Count
	}
	return counts, nil
}

// The file ID can be reused by a draft. Recheck the bytes captured by the
// service while holding the file lock, before attaching them to a task.
func checkCoverSnapshot(tx *gorm.DB, task model.Task, lockedIDs []int64) error {
	var snapshot struct {
		CoverSHA    string `json:"cover_sha256"`
		PortraitSHA string `json:"portrait_cover_sha256"`
		SpaceSHA    string `json:"space_cover_sha256"`
	}
	if len(task.ResourceSnapshot) == 0 {
		return nil
	}
	if err := json.Unmarshal(task.ResourceSnapshot, &snapshot); err != nil {
		return err
	}
	for _, cover := range []struct {
		id  int64
		sha string
	}{
		{task.CoverFileID, snapshot.CoverSHA},
		{task.Content.PortraitCoverFileID, snapshot.PortraitSHA},
		{task.Content.SpaceCoverFileID, snapshot.SpaceSHA},
	} {
		if cover.sha == "" || !slices.Contains(lockedIDs, cover.id) {
			continue
		}
		var file filemodel.File
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "sha256").First(&file, cover.id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && file.SHA256 != cover.sha {
			return ErrConflict
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s Store) List(f Filter) ([]model.Task, int64, error) {
	q := s.query(f)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	out := []model.Task{}
	if err := q.Select(cancellationProjection).Order("id DESC").Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&out).Error; err != nil {
		return nil, 0, err
	}
	return out, total, s.populateTaskReadState(out)
}
func failedEditCandidate(v model.Task) bool {
	return v.Status == model.StatusFailed && v.CurrentAttemptID != nil && v.AuthorizedAt != nil &&
		v.CancelRequestedAt == nil && v.PlatformSubmissionID == nil && v.AcceptedAt == nil &&
		v.PlatformWorkID == nil && v.WorkID == nil && v.PublishedAt == nil
}

func safeFailedAttempt(v model.Task, a model.Attempt) bool {
	return a.PublicationID == v.ID && a.ExecutorUserID == v.OperatorID && a.Input.PlatformUID == v.PlatformAccountUID &&
		!taskHasSubmission(v) && safeDisposition(a) == model.StatusFailed
}

func (s Store) populateTaskReadState(tasks []model.Task) error {
	now := s.planNow(time.Now().UTC())
	byAttempt := make(map[uint64]*model.Task)
	var ids []uint64
	for i := range tasks {
		v := &tasks[i]
		v.VerificationRequired = v.VerificationRequiredAt(now)
		v.SuggestedWorkURL = model.SuggestedWorkURL(v.Platform, v.PlatformSubmissionID)
		v.PreviewURL = model.PreviewURL(v.Platform, v.PlatformSubmissionID)
		if manualClaimStatus(*v) && v.CurrentAttemptID == nil {
			v.ManualPublishReady = manualClaimTaskReady(*v, now)
		}
		v.FailedAttemptUnsafe = v.Status == model.StatusFailed && v.CurrentAttemptID != nil
		if v.CurrentAttemptID != nil && (manualClaimStatus(*v) || v.Status == model.StatusUncertain || v.Status == model.StatusScheduled) {
			id := *v.CurrentAttemptID
			ids = append(ids, id)
			byAttempt[id] = v
		}
	}
	if len(ids) > 0 {
		var attempts []model.Attempt
		if err := s.DB.Select("id", "publication_id", "executor_user_id", "status", "result_status", "result_hash", "evidence_json", "input_snapshot_json", "submit_started_at", "resolved_at", "resolution_note", "scene_closed_at", "manual_receipt_json").Where("id IN ?", ids).Find(&attempts).Error; err != nil {
			return err
		}
		for _, attempt := range attempts {
			v := byAttempt[attempt.ID]
			if v.Status == model.StatusFailed {
				safelyFailed := safeFailedAttempt(*v, attempt)
				v.FailedAttemptUnsafe = !safelyFailed
				v.CanEditFailed = failedEditCandidate(*v) && safelyFailed
				v.ManualPublishReady = safelyFailed && manualClaimTaskReady(*v, now)
			}
			if v.Status == model.StatusScheduled && attempt.PublicationID == v.ID && attempt.ExecutorUserID == v.OperatorID &&
				attempt.Input.PlatformUID == v.PlatformAccountUID && safeDisposition(attempt) == model.StatusScheduled {
				v.ScheduledResolveReady = scheduledReceiptMatches(*v, attempt)
			}
			if v.Status == model.StatusUncertain &&
				attempt.PublicationID == v.ID && attempt.ExecutorUserID == v.OperatorID {
				v.ManualAttempt = !attempt.Input.AutomaticallySubmits()
				v.ManualResolveReady = v.ManualAttempt && attempt.SceneClosedAt != nil && attempt.Status == model.AttemptStatusInterrupted
			}
		}
	}
	s.populateQueueBlocks(tasks, now)
	return nil
}

func (s Store) populateQueueBlocks(tasks []model.Task, now time.Time) {
	if s.DB == nil {
		return
	}
	for i := range tasks {
		v := &tasks[i]
		if v.Status != model.StatusPending && v.Status != model.StatusQueued {
			continue
		}
		if v.NotBefore != nil && v.NotBefore.After(now) {
			setTaskBlock(v, model.CodeQueueNotBefore, model.BlockCodeMessage(model.CodeQueueNotBefore))
			continue
		}
		if v.Status != model.StatusQueued {
			continue
		}
		if blockCode := s.diagnoseQueuedBlock(v, now); blockCode != "" {
			setTaskBlock(v, blockCode, model.BlockCodeMessage(blockCode))
		}
	}
}

func setTaskBlock(v *model.Task, code, message string) {
	v.BlockCode = code
	if message == "" {
		message = model.BlockCodeMessage(code)
	}
	v.ExecutionBlock = &model.TaskExecutionBlock{Code: code, Message: message}
}

func (s Store) diagnoseQueuedBlock(v *model.Task, now time.Time) string {
	var pausedCount int64
	if v.MediaAccountID > 0 {
		if err := s.DB.Table("account_sync_state").Where("media_account_id=? AND status='paused'", v.MediaAccountID).Count(&pausedCount).Error; err == nil && pausedCount > 0 {
			return model.CodeQueueAccountRiskPaused
		}
	}
	var snap struct {
		Profile string `json:"browser_profile_id"`
	}
	if len(v.ResourceSnapshot) > 0 && json.Unmarshal(v.ResourceSnapshot, &snap) == nil && snap.Profile != "" {
		if pid, err := strconv.ParseUint(snap.Profile, 10, 64); err == nil && pid > 0 {
			var maintCount int64
			if err := s.DB.Table("browser_profiles").Where("id=? AND ((reserved_proxy_id IS NOT NULL AND reserved_proxy_id<>'') OR (cookie_operation_id IS NOT NULL AND cookie_operation_id<>''))", pid).Count(&maintCount).Error; err == nil && maintCount > 0 {
				return model.CodeBrowserProfileMaint
			}
			var busyCount int64
			if err := s.DB.Model(&model.ProfileUse{}).Where("browser_profile_id=? AND released_at IS NULL", pid).Count(&busyCount).Error; err == nil && busyCount > 0 {
				return model.CodeBrowserProfileBusy
			}
		}
	}
	return ""
}

func manualClaimTaskReady(task model.Task, now time.Time) bool {
	return manualClaimStatus(task) && task.CancelRequestedAt == nil && (task.NotBefore == nil || !task.NotBefore.After(now))
}

func audit(tx *gorm.DB, actor int64, task uint64, action string, revision uint64) error {
	return auditDetails(tx, actor, task, action, map[string]any{"revision": revision})
}
func auditDetails(tx *gorm.DB, actor int64, task uint64, action string, details any) error {
	var actorValue any
	if actor > 0 {
		actorValue = actor
	}
	return tx.Exec(`INSERT INTO audit_logs(id,actor_user_id,action,target_type,target_id,summary_json,created_at) VALUES(?,?,?,'publication',?,?,?)`, id.NewID("audit"), actorValue, action, fmt.Sprint(task), mustJSON(details), time.Now().UTC()).Error
}

func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

// FileReferenced is read while the caller holds the operations file row lock.
func FileReferenced(tx *gorm.DB, fileID int64) (bool, error) {
	return publicationCoverReferenced(tx, fileID, 0, 0)
}

func tasksUsingCover(db *gorm.DB, id int64) *gorm.DB {
	key := strconv.FormatInt(id, 10)
	return db.Model(&model.Task{}).Where(`(cover_file_id=? OR
 JSON_UNQUOTE(JSON_EXTRACT(content_json,'$.portrait_cover_file_id'))=? OR
 JSON_UNQUOTE(JSON_EXTRACT(content_json,'$.space_cover_file_id'))=? OR
 JSON_UNQUOTE(JSON_EXTRACT(content_json,'$.cover_crop.source_file_id'))=? OR
 JSON_UNQUOTE(JSON_EXTRACT(content_json,'$.portrait_cover_crop.source_file_id'))=? OR
 JSON_UNQUOTE(JSON_EXTRACT(content_json,'$.space_cover_crop.source_file_id'))=?)`, id, key, key, key, key, key)
}

func attemptsUsingCover(db *gorm.DB, id int64) *gorm.DB {
	key := strconv.FormatInt(id, 10)
	return db.Model(&model.Attempt{}).Where(`(JSON_UNQUOTE(JSON_EXTRACT(input_snapshot_json,'$.content.cover_file_id'))=? OR
 JSON_UNQUOTE(JSON_EXTRACT(input_snapshot_json,'$.content.portrait_cover_file_id'))=? OR
 JSON_UNQUOTE(JSON_EXTRACT(input_snapshot_json,'$.content.space_cover_file_id'))=? OR
 JSON_UNQUOTE(JSON_EXTRACT(input_snapshot_json,'$.content.cover_crop.source_file_id'))=? OR
 JSON_UNQUOTE(JSON_EXTRACT(input_snapshot_json,'$.content.portrait_cover_crop.source_file_id'))=? OR
 JSON_UNQUOTE(JSON_EXTRACT(input_snapshot_json,'$.content.space_cover_crop.source_file_id'))=?)`, key, key, key, key, key, key)
}

func publicationCoverReferenced(tx *gorm.DB, fileID int64, exceptTask, exceptBatch uint64) (bool, error) {
	var count int64
	tasks := tasksUsingCover(tx, fileID)
	if exceptTask != 0 {
		tasks = tasks.Where("id<>?", exceptTask)
	}
	err := tasks.Count(&count).Error
	if err != nil || count > 0 {
		return count > 0, err
	}
	err = attemptsUsingCover(tx, fileID).Count(&count).Error
	if err != nil || count > 0 {
		return count > 0, err
	}
	return batchFileReferenced(tx, fileID, exceptBatch)
}

// FileReference identifies references without exposing task or attempt content.
type FileReference struct {
	Kind string
	ID   string
}

func ListFileReference(db *gorm.DB, a identity.PublicUser, id int64) ([]FileReference, error) {
	out := []FileReference{}
	var taskIDs, attemptIDs []uint64
	allowed := (Store{DB: db}).query(Filter{Actor: a}).Select("id")
	if e := tasksUsingCover(db, id).Where("id IN (?)", allowed).Pluck("id", &taskIDs).Error; e != nil {
		return nil, e
	}
	if e := attemptsUsingCover(db, id).Where("publication_id IN (?)", allowed).Pluck("id", &attemptIDs).Error; e != nil {
		return nil, e
	}
	for _, id := range taskIDs {
		out = append(out, FileReference{Kind: "publication", ID: strconv.FormatUint(id, 10)})
	}
	for _, id := range attemptIDs {
		out = append(out, FileReference{Kind: "publication_attempt", ID: strconv.FormatUint(id, 10)})
	}
	batch, err := listBatchFileReferences(db, a, id)
	return append(out, batch...), err
}

func cropSourceIDs(content model.Content) []int64 {
	var ids []int64
	for _, crop := range []*model.CoverCrop{content.CoverCrop, content.PortraitCoverCrop, content.SpaceCoverCrop} {
		if crop != nil && !slices.Contains(ids, crop.SourceFileID) {
			ids = append(ids, crop.SourceFileID)
		}
	}
	return ids
}
func taskCoverIDs(v model.Task) []int64 {
	ids := []int64{v.CoverFileID}
	for _, source := range cropSourceIDs(v.Content) {
		if source != v.CoverFileID {
			ids = append(ids, source)
		}
	}
	for _, id := range []int64{v.Content.PortraitCoverFileID, v.Content.SpaceCoverFileID} {
		if id > 0 && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}
