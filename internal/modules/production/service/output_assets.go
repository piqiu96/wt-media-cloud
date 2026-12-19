package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
)

type outputPageRepository interface {
	Page(context.Context, repository.ComposeOutputFilter, int, int) (repository.ComposeOutputPage, error)
}
type outputTemplateRepository interface {
	OriginalTemplate(string, uint32) (model.ComposeTemplate, bool, error)
}

func outputDownloadTitle(o model.CompositeOutput) string {
	if o.Name != "" {
		return o.Name
	}
	return fmt.Sprintf("成片-%d", o.ID)
}
func (s *ComposeOutputService) outputFilter(actor identity.PublicUser, input ListComposeOutputsInput) (repository.ComposeOutputFilter, bool, error) {
	f := repository.ComposeOutputFilter{Source: strings.TrimSpace(input.Source), Search: strings.TrimSpace(input.Search), CreatedFrom: input.CreatedFrom, CreatedBefore: input.CreatedBefore, MaterialID: input.MaterialID, BatchID: input.BatchID, Platform: input.Platform, TriggerType: input.TriggerType, PublishStatus: input.PublishStatus, VideoStatus: input.VideoStatus, ExcludeOutputIDs: input.ExcludeOutputIDs, ExcludeArchived: input.ExcludeArchived}
	invalid := func() (repository.ComposeOutputFilter, bool, error) { return f, false, ErrComposeOutputInvalid }
	if actor.Status != identity.UserStatusEnabled {
		return f, false, ErrComposeOutputForbidden
	}
	if input.Page < 0 || (input.Page > 0 && input.Page-1 > math.MaxInt/100) || input.PageSize < 0 || input.PageSize > 100 || input.MaterialID < 0 || input.BatchID < 0 || input.CategoryID < 0 || len([]rune(f.Source)) > 100 || len([]rune(f.Search)) > 100 {
		return invalid()
	}
	if f.Platform != "" && !slices.Contains([]string{"bilibili", "baidu", "xiaohongshu"}, f.Platform) {
		return invalid()
	}
	if input.VideoStatus != "" && !slices.Contains([]string{"ready", "failed", "unknown"}, input.VideoStatus) {
		return invalid()
	}
	if f.TriggerType != "" && !slices.Contains([]string{"manual", "immediate", "scheduled"}, f.TriggerType) {
		return invalid()
	}
	if f.PublishStatus != "" && !slices.Contains([]string{"pending_publish", "published", "archived"}, f.PublishStatus) {
		return invalid()
	}
	if !f.CreatedFrom.IsZero() && !f.CreatedBefore.IsZero() && !f.CreatedFrom.Before(f.CreatedBefore) {
		return invalid()
	}
	scope, err := resolveComposeListScope(actor, input.TeamID, input.OperatorID, input.OperatorScope)
	if err != nil {
		if errors.Is(err, errComposeScopeForbidden) {
			return f, false, ErrComposeOutputForbidden
		}
		return invalid()
	}
	if input.OutputIDs != nil {
		for _, id := range input.OutputIDs {
			if id <= 0 {
				return invalid()
			}
		}
		f.RestrictIDs, f.OutputIDs = true, input.OutputIDs
	}
	f.TeamID = scope.TeamID
	f.OperatorID = scope.OperatorID
	ids := append([]identity.CategoryID(nil), input.CategoryIDs...)
	if input.CategoryID > 0 {
		if len(ids) > 0 && !slices.Contains(ids, input.CategoryID) {
			return f, true, nil
		}
		ids = []identity.CategoryID{input.CategoryID}
	}
	for _, id := range ids {
		if id <= 0 {
			return invalid()
		}
		if actor.Role == identity.RoleOperator && !slices.Contains(actor.CategoryIDs, id) {
			return f, false, ErrComposeOutputForbidden
		}
	}
	if actor.Role == identity.RoleOperator && len(ids) == 0 {
		ids = append(ids, actor.CategoryIDs...)
		if len(ids) == 0 {
			return f, true, nil
		}
	}
	f.CategoryIDs = ids
	return f, false, nil
}
func outputPage(input ListComposeOutputsInput) (int, int) {
	p, n := input.Page, input.PageSize
	if p == 0 {
		p = 1
	}
	if n == 0 {
		n = 20
	}
	return p, n
}
func ListComposeOutputPage(ctx context.Context, actor identity.PublicUser, input ListComposeOutputsInput) (repository.ComposeOutputPage, error) {
	return wiredComposeOutputService().Page(ctx, actor, input)
}
func (s *ComposeOutputService) Page(ctx context.Context, actor identity.PublicUser, input ListComposeOutputsInput) (repository.ComposeOutputPage, error) {
	p, n := outputPage(input)
	result := repository.ComposeOutputPage{Items: []model.CompositeOutput{}, Page: p, PageSize: n}
	f, empty, err := s.outputFilter(actor, input)
	if err != nil || empty {
		return result, err
	}
	repo, ok := s.outputs.(outputPageRepository)
	if !ok {
		return result, errors.New("output paging unavailable")
	}
	result, err = repo.Page(ctx, f, p, n)
	if err != nil {
		return result, err
	}
	result.Items, err = s.withOperatorNames(result.Items)
	if err != nil {
		return result, err
	}
	if err = s.projectOutputFacts(ctx, actor.ID, result.Items); err != nil {
		return repository.ComposeOutputPage{}, err
	}
	for i := range result.Items {
		if err = s.decorateOutput(ctx, actor, &result.Items[i]); err != nil {
			return repository.ComposeOutputPage{}, err
		}
	}
	return result, nil
}
func (s *ComposeOutputService) requireObject(ctx context.Context, o model.CompositeOutput) error {
	if strings.TrimSpace(o.ObjectKey) == "" {
		return ErrComposeOutputUnavailable
	}
	// Timestamp the start of the check so a slow older response cannot overwrite
	// a newer observation. Storage errors leave the last known state intact.
	checkedAt := s.now()
	exists, err := s.links.ObjectExists(ctx, o.ObjectKey)
	if err != nil {
		return ErrComposeOutputVerificationFailed
	}
	status := "failed"
	if exists {
		status = "ready"
	}
	if err := s.outputs.SaveVideoObservation(ctx, o.ID, o.ObjectKey, status, checkedAt); err != nil {
		return fmt.Errorf("record compose output availability: %w", err)
	}
	if !exists {
		return ErrComposeOutputUnavailable
	}
	return nil
}
func (s *ComposeOutputService) originalTemplate(o model.CompositeOutput) (model.ComposeTemplate, bool, error) {
	repo, ok := s.outputs.(outputTemplateRepository)
	if !ok {
		return model.ComposeTemplate{}, false, nil
	}
	return repo.OriginalTemplate(o.TemplateCode, o.TemplateVersion)
}
func safeOutputSchema(raw json.RawMessage) json.RawMessage {
	var schema map[string]any
	if json.Unmarshal(raw, &schema) != nil {
		return json.RawMessage(`{}`)
	}
	var clean func(any)
	clean = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for key, value := range x {
				if strings.HasSuffix(key, "_url") {
					if prop, ok := value.(map[string]any); ok {
						delete(prop, "default")
						delete(prop, "examples")
						delete(prop, "example")
						delete(prop, "const")
						delete(prop, "enum")
					}
				}
				clean(value)
			}
		case []any:
			for _, v := range x {
				clean(v)
			}
		}
	}
	clean(schema)
	out, _ := json.Marshal(schema)
	return out
}
func (s *ComposeOutputService) decorateOutput(ctx context.Context, actor identity.PublicUser, o *model.CompositeOutput) error {
	if err := s.decorateThumbnail(ctx, o); err != nil {
		return err
	}
	status := o.Video.Status
	if status == "" {
		status = "unknown"
		o.Video.Status = status
	}
	o.Actions = model.ComposeOutputActions{Download: status == "ready", RemakeReason: "原始制作信息不完整，请从素材新建"}
	if status == "failed" {
		o.Video.Reason = "成片文件不可用"
	} else if status == "unknown" {
		o.Video.Reason = "成片文件状态未知，请通过预览校验"
	}
	o.Actions.DownloadReason = o.Video.Reason
	if !canDownloadLocally(actor) {
		o.Actions.Download = false
		o.Actions.DownloadReason = "仅运营和高级运营可下载到本机"
	}
	task, found, err := s.tasks.Find(o.TaskID)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	if _, err = repository.ManualSourceSetting(*o, task); err != nil {
		return nil
	}
	strategy, found, err := s.strategies.Find(o.StrategyID)
	if err != nil {
		return err
	}
	if !found || !canReadStrategy(actor, strategy) || repository.ValidateManualSourceStrategy(*o, strategy) != nil {
		o.Actions.RemakeReason = "原策略不可用或归属已变化"
		return nil
	}
	template, found, err := s.originalTemplate(*o)
	if err != nil {
		return err
	}
	definition, deployedErr := deployedTemplate(o.TemplateCode, o.TemplateVersion)
	if !found || deployedErr != nil || template.Status != "active" || template.ExecutorID != definition.ExecutorID || !sameJSON(template.Schema, definition.Schema) {
		o.Actions.RemakeReason = "原模板版本不可用"
		return nil
	}
	if _, validationErr := definition.Executor.ValidateParams(task.ConfigSnapshot); validationErr != nil {
		o.Actions.RemakeReason = "原制作参数无法执行"
		return nil
	}
	_, valid, err := resolveComposeOperator(s.operators, o.TeamID, o.CategoryID, *o.OperatorID)
	if err != nil {
		return err
	}
	if !valid {
		o.Actions.RemakeReason = "原负责人不可用"
		return nil
	}
	material, found, err := s.materials.FindMaterial(o.MaterialID)
	if err != nil {
		return err
	}
	if !found || int64(material.TeamID) != o.TeamID || material.CategoryID == nil || *material.CategoryID != o.CategoryID {
		o.Actions.RemakeReason = "原素材不可用"
		return nil
	}
	// Availability is a source fact; it is independent of the output object's presence.
	if checker, ok := s.materials.(interface {
		OutputInputAvailable(model.Material) (bool, error)
	}); ok {
		available, err := checker.OutputInputAvailable(material)
		if err != nil {
			return ErrComposeOutputVerificationFailed
		}
		if !available {
			o.Actions.RemakeReason = "原素材不可获取"
			return nil
		}
	} else {
		o.Actions.RemakeReason = "原素材可获取状态未知"
		return nil
	}
	o.Actions.Remake = true
	o.Actions.RemakeReason = ""
	return nil
}
func (mysqlStore) OutputInputAvailable(material model.Material) (bool, error) {
	return material.Status == model.MaterialAvailable && (strings.TrimSpace(material.SourceURL) != "" ||
		(material.VideoStatus == model.VideoReady && material.SourceObjectKey != "")), nil
}

func (s *ComposeOutputService) projectOutputFacts(ctx context.Context, viewer identity.UserID, items []model.CompositeOutput) error {
	source, ok := s.outputs.(interface {
		Publications(context.Context, []int64) ([]repository.OutputPublication, error)
	})
	if !ok || len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	byID := make(map[int64]map[string]string, len(items))
	for index := range items {
		item := &items[index]
		states := make(map[string]string, len(item.Platforms))
		for _, platform := range item.Platforms {
			states[platform] = "unarranged"
		}
		item.PlatformStatuses = states
		byID[item.ID] = states
		ids = append(ids, item.ID)
	}
	if s.downloadStatuses != nil {
		statuses, err := s.downloadStatuses(viewer, ids)
		if err != nil {
			return err
		}
		for index := range items {
			items[index].DownloadStatus = downloadStatusOf(statuses[items[index].ID])
		}
	}
	rows, err := source.Publications(ctx, ids)
	if err != nil {
		return err
	}
	for _, row := range rows {
		states := byID[row.OutputID]
		if states[row.Platform] == "" || states[row.Platform] == "published" {
			continue
		}
		if row.Published {
			states[row.Platform] = "published"
		} else {
			states[row.Platform] = "arranged"
		}
	}
	return nil
}
