package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	"strings"
	"time"
	"unicode/utf8"
)

type PlanRepository interface {
	PlanRowsByIDs([]uint64) (map[uint64][]model.Batch, error)
	CreatePlan(model.Plan, []model.PlanStructureBatch) (model.Plan, []model.Batch, error)
	EditPlanStructure(model.Plan, uint64, []model.PlanStructureBatch) (model.Plan, []model.Batch, error)
	GetPlan(uint64) (model.Plan, []model.Batch, error)
	PlanByRequest(int64, string) (model.Plan, []model.Batch, error)
	ListPlans(repository.PlanFilter) ([]model.Plan, int64, error)
	PlanBatchPage(uint64, int, int, string, *bool) ([]model.Batch, int64, error)
	ListPlanRecords(uint64, int, int) ([]model.PlanRecord, int64, error)
}
type PlanInput struct {
	Name      string                     `json:"name"`
	DateStart string                     `json:"date_start"`
	DateEnd   string                     `json:"date_end"`
	Note      string                     `json:"note"`
	Goals     []model.PlanGoal           `json:"goals"`
	Batches   []model.PlanStructureBatch `json:"batches"`
}
type CreatePlanInput struct {
	PlanInput
	RequestKey string `json:"request_key"`
}
type StructurePlanInput struct {
	PlanInput
	ExpectedRevision uint64 `json:"expected_revision,string"`
}
type ValidatePlanInput struct {
	PlanInput
	PlanID           uint64 `json:"plan_id,string"`
	ExpectedRevision uint64 `json:"expected_revision,string"`
}
type PlanIssue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type PlanValidation struct {
	Valid  bool        `json:"valid"`
	Issues []PlanIssue `json:"issues"`
}
type PlanBatchView struct {
	BatchID    uint64            `json:"batch_id,string"`
	RowKey     string            `json:"row_key"`
	GroupOrder uint32            `json:"group_order"`
	BatchOrder uint32            `json:"batch_order"`
	Batch      model.BatchDetail `json:"batch"`
	model.PlanBatchSchedule
	Configured         bool                         `json:"configured"`
	HandedOffAt        *time.Time                   `json:"handed_off_at"`
	AllowedActions     []string                     `json:"allowed_actions"`
	ActionBlockers     []any                        `json:"action_blockers"`
	FrozenConfirmation *model.PlanBatchConfirmation `json:"frozen_confirmation"`
}
type PlanView struct {
	model.Plan
	Progress                  string           `json:"progress"`
	GoalResults               []PlanGoalResult `json:"goal_results"`
	BatchCount                int              `json:"batch_count"`
	ProcessedBatchCount       int              `json:"processed_batch_count"`
	PublishedCount            int64            `json:"published_count"`
	PendingCount              int64            `json:"pending_count"`
	VerificationRequiredCount int64            `json:"verification_required_count"`
	AllowedActions            []string         `json:"allowed_actions"`
	ActionBlockers            []any            `json:"action_blockers"`
	HandoffBasis              any              `json:"handoff_basis"`
}
type PlanGoalResult struct {
	model.PlanGoal
	PublishedCount int64 `json:"published_count"`
	Shortfall      int64 `json:"shortfall"`
}
type PlanDetail struct {
	Plan    PlanView        `json:"plan"`
	Batches []PlanBatchView `json:"batches"`
	Issues  []PlanIssue     `json:"issues"`
}

func planRead(a identity.PublicUser, p model.Plan) bool {
	if a.ID <= 0 || a.Status != identity.UserStatusEnabled || len(p.Goals) == 0 {
		return false
	}
	team := identity.TeamID(p.TeamID)
	for _, g := range p.Goals {
		if !a.CanAccess(identity.UserID(p.OwnerID), &team, identity.CategoryID(g.CategoryID)) {
			return false
		}
	}
	return true
}
func planOwn(a identity.PublicUser, p model.Plan) bool {
	return canPrepareBatch(a) && int64(a.ID) == p.OwnerID && int64(*a.TeamID) == p.TeamID
}
func planModel(a identity.PublicUser, in PlanInput) model.Plan {
	return model.Plan{TeamID: int64(*a.TeamID), OwnerID: int64(a.ID), CreatedBy: int64(a.ID), Name: in.Name, DateStart: in.DateStart, DateEnd: in.DateEnd, Note: in.Note, Goals: in.Goals}
}
func (s *Service) validatePlan(a identity.PublicUser, in PlanInput) error {
	return s.validatePlanSchedule(a, planModelForValidation(a, in), in)
}
func planModelForValidation(a identity.PublicUser, in PlanInput) model.Plan {
	if !canPrepareBatch(a) {
		return model.Plan{}
	}
	return planModel(a, in)
}
func (s *Service) validatePlanSchedule(a identity.PublicUser, p model.Plan, in PlanInput) error {
	if !canPrepareBatch(a) {
		return ErrNotFound
	}
	if !validBatchName(in.Name) || utf8.RuneCountInString(in.Note) > 2000 || len(in.Goals) == 0 || len(in.Goals) > 1000 {
		return ErrInvalid
	}
	for _, g := range in.Goals {
		if !platformEnabled(g.Platform) {
			return ErrClosed
		}
		if g.TargetCount > maxSafeTarget {
			return ErrInvalid
		}
		if e := s.checkBatchCategory(a, g.CategoryID); e != nil {
			return e
		}
	}
	if e := repository.ValidatePlanStructure(p, in.Batches); e != nil {
		return ErrInvalid
	}
	members := map[int64]identity.PublicUser{int64(a.ID): a}
	for _, row := range in.Batches {
		if row.OperatorID == nil || *row.OperatorID == p.OwnerID {
			continue
		}
		if a.Role != identity.RoleSeniorOperator {
			return ErrNotFound
		}
		id := *row.OperatorID
		member, known := members[id]
		if !known {
			var err error
			member, known, err = identity.ResolveUser(identity.UserID(id))
			if err != nil {
				return err
			}
			if !known {
				return ErrNotFound
			}
			members[id] = member
		}
		if !canAssignPlanBatch(p.TeamID, member, row.Targets) {
			return ErrNotFound
		}
	}
	return nil
}

func canAssignPlanBatch(team int64, member identity.PublicUser, targets []model.BatchTarget) bool {
	if !canPrepareBatch(member) || int64(*member.TeamID) != team {
		return false
	}
	for _, target := range targets {
		if !member.CanAccess(member.ID, member.TeamID, identity.CategoryID(target.CategoryID)) {
			return false
		}
	}
	return true
}

func canReadPlanAssignment(a identity.PublicUser, b model.Batch) bool {
	return ownsBatch(a, b) && canReadBatch(a, b)
}
func planAssignmentVisible(a identity.PublicUser, rows []model.Batch) bool {
	for _, row := range rows {
		if canReadPlanAssignment(a, row) {
			return true
		}
	}
	return false
}
func (s *Service) readPlan(a identity.PublicUser, id uint64) (model.Plan, []model.Batch, error) {
	if s.PlanRepo == nil {
		return model.Plan{}, nil, errors.New("plan repository unavailable")
	}
	p, b, e := s.PlanRepo.GetPlan(id)
	if e == nil && !planRead(a, p) && (int64(a.ID) == p.OwnerID || !planAssignmentVisible(a, b)) {
		return model.Plan{}, nil, ErrNotFound
	}
	return p, b, e
}
func (s *Service) CreatePlan(a identity.PublicUser, in CreatePlanInput) (PlanDetail, error) {
	if !canPrepareBatch(a) {
		return PlanDetail{}, ErrNotFound
	}
	if strings.TrimSpace(in.RequestKey) != in.RequestKey || len(in.RequestKey) == 0 || len(in.RequestKey) > 128 {
		return PlanDetail{}, ErrInvalid
	}
	raw, _ := json.Marshal(in)
	hash := sha256.Sum256(raw)
	digest := hex.EncodeToString(hash[:])
	p, b, e := s.PlanRepo.PlanByRequest(int64(a.ID), in.RequestKey)
	if e == nil {
		if !planRead(a, p) {
			return PlanDetail{}, ErrNotFound
		}
		if p.RequestHash != digest {
			return PlanDetail{}, ErrConflict
		}
		return s.planDetail(a, p, b)
	}
	if !errors.Is(e, ErrNotFound) {
		return PlanDetail{}, e
	}
	if e = s.validatePlan(a, in.PlanInput); e != nil {
		return PlanDetail{}, e
	}
	for _, r := range in.Batches {
		if r.BatchID != nil {
			return PlanDetail{}, ErrInvalid
		}
	}
	p = planModel(a, in.PlanInput)
	p.RequestKey = in.RequestKey
	p.RequestHash = digest
	p.CreatedAt = time.Now().UTC()
	p.UpdatedAt = p.CreatedAt
	p, b, e = s.PlanRepo.CreatePlan(p, in.Batches)
	if e != nil {
		return PlanDetail{}, e
	}
	return s.planDetail(a, p, b)
}
func (s *Service) EditPlan(a identity.PublicUser, id uint64, in StructurePlanInput) (PlanDetail, error) {
	p, _, e := s.readPlan(a, id)
	if e != nil {
		return PlanDetail{}, e
	}
	if !planOwn(a, p) {
		return PlanDetail{}, ErrNotFound
	}
	if in.ExpectedRevision == 0 {
		return PlanDetail{}, ErrInvalid
	}
	candidate := planModel(a, in.PlanInput)
	candidate.StartedAt = p.StartedAt
	if e = s.validatePlanSchedule(a, candidate, in.PlanInput); e != nil {
		return PlanDetail{}, e
	}
	p.Name = in.Name
	p.Note = in.Note
	p.DateStart = in.DateStart
	p.DateEnd = in.DateEnd
	p.Goals = in.Goals
	p, b, e := s.PlanRepo.EditPlanStructure(p, in.ExpectedRevision, in.Batches)
	if e != nil {
		return PlanDetail{}, e
	}
	return s.planDetail(a, p, b)
}
func (s *Service) GetPlan(a identity.PublicUser, id uint64) (PlanDetail, error) {
	p, b, e := s.readPlan(a, id)
	if e != nil {
		return PlanDetail{}, e
	}
	return s.planDetail(a, p, b)
}
func (s *Service) planDetail(a identity.PublicUser, p model.Plan, b []model.Batch) (PlanDetail, error) {
	full := planRead(a, p)
	visibleBatches := map[uint64]bool{}
	rows := []PlanBatchView{}
	for _, batch := range b {
		if full || canReadPlanAssignment(a, batch) {
			visibleBatches[batch.ID] = true
			rows = append(rows, planBatchView(a, model.ProjectPlanBatch(p, batch)))
		}
	}
	if !full {
		goals := []model.PlanGoal{}
		for _, goal := range p.Goals {
			if a.CanAccess(a.ID, a.TeamID, identity.CategoryID(goal.CategoryID)) {
				goals = append(goals, goal)
			}
		}
		p.Goals = goals
		p.Note = ""
	}
	v := PlanView{Plan: p, Progress: "preparing", BatchCount: len(rows), GoalResults: []PlanGoalResult{}, AllowedActions: []string{}, ActionBlockers: []any{}}
	if p.StartedAt != nil {
		v.Progress = "running"
	}
	if p.Status == "paused" {
		v.Progress = "manual_paused"
	}
	if p.StoppedAt != nil {
		v.Progress = "stopping"
	}
	if p.EndedAt != nil {
		v.Progress = "ended"
	}
	if planOwn(a, p) && model.PlanAcceptsScheduling(p) {
		v.AllowedActions = append(v.AllowedActions, "edit", "cancel")
		if p.StartedAt != nil {
			v.AllowedActions = append(v.AllowedActions, "append")
		}
	}
	if p.Status == "not_started" && (planOwn(a, p) || planAssignmentVisible(a, b)) {
		v.AllowedActions = append(v.AllowedActions, "execute")
	}
	if full && p.Status == "ended" && canPrepareBatch(a) {
		v.AllowedActions = append(v.AllowedActions, "copy")
	}
	for _, g := range p.Goals {
		v.GoalResults = append(v.GoalResults, PlanGoalResult{PlanGoal: g, Shortfall: g.TargetCount})
	}
	for _, batch := range b {
		if visibleBatches[batch.ID] && model.PlanBatchClosed(batch) {
			v.ProcessedBatchCount++
		}
	}
	if reader, ok := s.PlanRepo.(PlanExecutionReadRepository); ok && p.StartedAt != nil {
		now := time.Now().UTC()
		state, err := reader.PlanProgress(p.ID, now)
		if err != nil {
			return PlanDetail{}, err
		}
		allClosed := len(state.Batches) > 0
		for _, batch := range state.Batches {
			allClosed = allClosed && model.PlanBatchClosed(batch)
		}
		works := map[uint64]bool{}
		for _, task := range state.Tasks {
			if task.BatchID == nil || !visibleBatches[*task.BatchID] {
				continue
			}
			if task.VerificationRequiredAt(now) {
				v.VerificationRequiredCount++
			}
			switch task.Status {
			case model.StatusPending, model.StatusQueued, model.StatusRunning, model.StatusAwaitingHuman, model.StatusUncertain:
				v.PendingCount++
			}
			if task.Status != model.StatusPublished || task.WorkID == nil || task.VerificationRequired || works[*task.WorkID] {
				continue
			}
			works[*task.WorkID] = true
			for i := range v.GoalResults {
				g := &v.GoalResults[i]
				if task.Platform == g.Platform && task.CategoryID == g.CategoryID {
					g.PublishedCount++
					g.Shortfall = max(0, g.TargetCount-g.PublishedCount)
					v.PublishedCount++
					break
				}
			}
		}
		if model.PlanAcceptsScheduling(p) && allClosed && v.PendingCount == 0 && v.VerificationRequiredCount == 0 {
			v.Progress = "ready_to_finish"
			if planOwn(a, p) {
				v.AllowedActions = append(v.AllowedActions, "finish")
			}
		} else if model.PlanAcceptsScheduling(p) && v.VerificationRequiredCount > 0 {
			v.Progress = "waiting_verification"
		}
	}
	return PlanDetail{Plan: v, Batches: rows, Issues: []PlanIssue{}}, nil
}
func planBatchView(a identity.PublicUser, b model.Batch) PlanBatchView {
	b = projectBatch(a, b)
	r := PlanBatchView{BatchID: b.ID, Batch: model.BatchDetail{Batch: b, Config: b.Config, Readiness: b.Readiness}, Configured: b.PlanConfiguredAt != nil, HandedOffAt: b.HandedOffAt, AllowedActions: b.AllowedActions, ActionBlockers: []any{}, FrozenConfirmation: b.FrozenConfirmation}
	if b.Config.PlanSchedule != nil {
		r.PlanBatchSchedule = *b.Config.PlanSchedule
	}
	for _, blocker := range b.ActionBlockers {
		r.ActionBlockers = append(r.ActionBlockers, blocker)
	}
	if b.PlanRowKey != nil {
		r.RowKey = *b.PlanRowKey
	}
	if b.PlanGroupOrder != nil {
		r.GroupOrder = *b.PlanGroupOrder
	}
	if b.PlanBatchOrder != nil {
		r.BatchOrder = *b.PlanBatchOrder
	}
	return r
}
func (s *Service) ListPlans(a identity.PublicUser, f repository.PlanFilter) (BatchPage[PlanView], error) {
	out := BatchPage[PlanView]{Items: []PlanView{}, Page: f.Page, PageSize: f.PageSize}
	if a.ID <= 0 || a.Status != identity.UserStatusEnabled {
		return out, ErrNotFound
	}
	if !validBatchPagination(f.Page, f.PageSize) || utf8.RuneCountInString(f.Search) > 100 || !validPlanStatus(f.Status) || f.Platform != "" && f.Platform != "baidu" && f.Platform != "bilibili" {
		return out, ErrInvalid
	}
	f.Actor = a
	p, n, e := s.PlanRepo.ListPlans(f)
	if e != nil {
		return out, e
	}
	ids := make([]uint64, 0, len(p))
	for _, row := range p {
		ids = append(ids, row.ID)
	}
	pageBatches, e := s.PlanRepo.PlanRowsByIDs(ids)
	if e != nil {
		return out, e
	}
	for _, p := range p {
		if !planRead(a, p) && !planAssignmentVisible(a, pageBatches[p.ID]) {
			continue
		}
		d, e := s.planDetail(a, p, pageBatches[p.ID])
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, d.Plan)
	}
	out.Total = n
	return out, nil
}
func validPlanStatus(s string) bool {
	return s == "" || s == "not_started" || s == "running" || s == "paused" || s == "stopping" || s == "ended"
}
func (s *Service) PlanBatches(a identity.PublicUser, id uint64, page, size int, status string, pending *bool) (BatchPage[PlanBatchView], error) {
	out := BatchPage[PlanBatchView]{Items: []PlanBatchView{}, Page: page, PageSize: size}
	p, visible, e := s.readPlan(a, id)
	if e != nil {
		return out, e
	}
	if !validBatchPagination(page, size) || !validBatchExecutionStatus(status) {
		return out, ErrInvalid
	}
	if !planRead(a, p) {
		if pending != nil {
			filtered, _, err := s.PlanRepo.PlanBatchPage(id, 1, 1000, status, pending)
			if err != nil {
				return out, err
			}
			visible = filtered
		}
		for _, b := range visible {
			if !canReadPlanAssignment(a, b) || status != "" && b.ExecutionStatus != status {
				continue
			}
			out.Total++
			if out.Total > int64((page-1)*size) && len(out.Items) < size {
				out.Items = append(out.Items, planBatchView(a, b))
			}
		}
		return out, nil
	}
	rows, n, e := s.PlanRepo.PlanBatchPage(id, page, size, status, pending)
	if e != nil {
		return out, e
	}
	for _, b := range rows {
		out.Items = append(out.Items, planBatchView(a, b))
	}
	out.Total = n
	return out, nil
}
func validBatchExecutionStatus(s string) bool {
	return s == "" || s == "not_started" || s == "running" || s == "paused" || s == "stopping" || s == "ended" || s == "cancelled"
}
func (s *Service) PlanRecords(a identity.PublicUser, id uint64, page, size int) (BatchPage[model.PlanRecord], error) {
	out := BatchPage[model.PlanRecord]{Items: []model.PlanRecord{}, Page: page, PageSize: size}
	p, _, e := s.readPlan(a, id)
	if e != nil {
		return out, e
	}
	if !validBatchPagination(page, size) {
		return out, ErrInvalid
	}
	if !planRead(a, p) {
		return out, nil
	}
	rows, n, e := s.PlanRepo.ListPlanRecords(id, page, size)
	out.Items = rows
	out.Total = n
	return out, e
}
func (s *Service) CopyPlan(a identity.PublicUser, id, revision uint64) (any, error) {
	p, bs, e := s.readPlan(a, id)
	if e != nil {
		return nil, e
	}
	if !canPrepareBatch(a) || !planRead(a, p) {
		return nil, ErrNotFound
	}
	if p.Revision != revision || p.Status != "ended" {
		return nil, ErrConflict
	}
	rows := []model.PlanStructureBatch{}
	for _, b := range bs {
		r := planBatchView(a, b)
		rows = append(rows, model.PlanStructureBatch{PlanBatchSchedule: model.PlanBatchSchedule{Note: r.Note}, RowKey: r.RowKey, Name: b.Name, Platform: b.Platform, GroupOrder: r.GroupOrder, BatchOrder: r.BatchOrder, Targets: b.Targets})
	}
	for _, g := range p.Goals {
		if e = s.checkBatchCategory(a, g.CategoryID); e != nil {
			return nil, e
		}
	}
	return map[string]any{"name": p.Name, "note": p.Note, "goals": p.Goals, "batches": rows}, nil
}
func (s *Service) ValidatePlan(a identity.PublicUser, in ValidatePlanInput) (PlanValidation, error) {
	candidate := planModelForValidation(a, in.PlanInput)
	if in.PlanID != 0 {
		p, _, e := s.readPlan(a, in.PlanID)
		if e != nil {
			return PlanValidation{}, e
		}
		if !planOwn(a, p) {
			return PlanValidation{}, ErrNotFound
		}
		if !model.PlanAcceptsScheduling(p) {
			return PlanValidation{}, repository.ErrParentBlocked
		}
		candidate.StartedAt = p.StartedAt
		if p.Revision != in.ExpectedRevision {
			return PlanValidation{}, ErrConflict
		}
	}
	e := s.validatePlanSchedule(a, candidate, in.PlanInput)
	if errors.Is(e, ErrInvalid) {
		return PlanValidation{Issues: []PlanIssue{{Code: "structure_invalid", Message: "平台类目逐格目标、顺序、日期或批次结构不一致"}}}, nil
	}
	if e != nil {
		return PlanValidation{}, e
	}
	return PlanValidation{Valid: true, Issues: []PlanIssue{}}, nil
}
