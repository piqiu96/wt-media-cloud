package repository

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	filerepo "github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func lockCoverCandidates(tx *gorm.DB, prior, next []int64) error {
	ids := append(append([]int64{}, prior...), next...)
	if len(ids) == 0 {
		return nil
	}
	var rows []filemodel.File
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id IN ?", ids).Order("id").Find(&rows).Error
}

func generatedCoverPosition(f filemodel.File, actor int64) string {
	if f.OwnerID != actor || f.UploadedAt == nil || f.DeletedAt != nil || f.ReclaimedObjectKey != nil || f.OriginalRemovalPending ||
		f.Type != "image" || f.PublicationCoverSlot == nil || !strings.HasPrefix(f.ObjectKey, filemodel.PublicationPrefix) {
		return ""
	}
	var info filemodel.ImageMetadata
	if json.Unmarshal(f.MetadataJSON, &info) != nil || info.Preview || (info.OriginType != "publication_crop" && info.OriginType != "publication_template") {
		return ""
	}
	return info.OriginNote
}

// The rendered image is a candidate until the editable record commits. A
// shared or historical cover keeps its original bytes and file identity.
func (s Store) keepCoverID(tx *gorm.DB, actor int64, prior, next int64, digest string, taskID, batchID uint64) (filemodel.File, error) {
	var previous, replacement filemodel.File
	if prior <= 0 || next <= 0 || prior == next {
		return previous, nil
	}
	if err := tx.First(&previous, prior).Error; err != nil {
		return filemodel.File{}, err
	}
	position := generatedCoverPosition(previous, actor)
	if position == "" {
		return filemodel.File{}, nil
	}
	if err := tx.First(&replacement, next).Error; err != nil {
		return filemodel.File{}, err
	}
	if generatedCoverPosition(replacement, actor) != position {
		return filemodel.File{}, nil
	}
	if digest != "" && replacement.SHA256 != digest {
		return filemodel.File{}, ErrConflict
	}
	used, err := publicationCoverReferenced(tx, prior, taskID, batchID)
	if used || err != nil {
		return filemodel.File{}, err
	}
	used, err = publicationCoverReferenced(tx, next, 0, 0)
	if used || err != nil {
		return filemodel.File{}, err
	}
	updated, err := s.ReplaceCover(tx, previous, replacement)
	if errors.Is(err, filerepo.ErrInUse) {
		return filemodel.File{}, nil
	}
	return updated, err
}

func coverPositions(content *model.Content) [3]*int64 {
	return [3]*int64{&content.CoverFileID, &content.PortraitCoverFileID, &content.SpaceCoverFileID}
}

func coverOccurrences(contents ...model.Content) map[int64]int {
	counts := make(map[int64]int)
	for _, content := range contents {
		for _, id := range coverPositions(&content) {
			if *id > 0 {
				counts[*id]++
			}
		}
	}
	return counts
}

func (s Store) keepTaskCoverIDs(tx *gorm.DB, prior model.Task, next *model.Task) error {
	var resources map[string]json.RawMessage
	if err := json.Unmarshal(next.ResourceSnapshot, &resources); err != nil {
		return err
	}
	if resources == nil {
		return nil
	}
	before, after := coverPositions(&prior.Content), coverPositions(&next.Content)
	before[0] = &prior.CoverFileID
	nextCount, priorCount := coverOccurrences(next.Content), coverOccurrences(prior.Content)
	for i, key := range []string{"cover", "portrait_cover", "space_cover"} {
		oldID, nextID := *before[i], *after[i]
		if priorCount[oldID] != 1 || nextCount[nextID] != 1 || nextCount[oldID] > 0 {
			continue
		}
		file, err := s.keepCoverID(tx, next.AuditActor, oldID, nextID, "", prior.ID, 0)
		if err != nil {
			return err
		}
		if file.ID == 0 {
			continue
		}
		*after[i] = file.ID
		resources[key+"_resource_path"], _ = json.Marshal(files.AccessPath(file))
		resources[key+"_name"], _ = json.Marshal(file.Name)
	}
	next.CoverFileID = next.Content.CoverFileID
	next.ResourceSnapshot, _ = json.Marshal(resources)
	return nil
}

func (s Store) keepBatchCoverIDs(tx *gorm.DB, prior model.Batch, next *model.Batch) error {
	oldRows := make(map[string]model.BatchCandidate, len(prior.Config.Candidates))
	oldContents := make([]model.Content, 0, len(prior.Config.Candidates))
	for _, row := range prior.Config.Candidates {
		oldRows[row.RowKey] = row
		oldContents = append(oldContents, row.Content)
	}
	newContents := make([]model.Content, 0, len(next.Config.Candidates))
	for _, row := range next.Config.Candidates {
		newContents = append(newContents, row.Content)
	}
	positions := []func(*model.BatchCoverResource) *string{
		func(resource *model.BatchCoverResource) *string { return &resource.CoverResourcePath },
		func(resource *model.BatchCoverResource) *string { return &resource.PortraitCoverResourcePath },
		func(resource *model.BatchCoverResource) *string { return &resource.SpaceCoverResourcePath },
	}
	resources := make(map[string]*model.BatchCoverResource, len(next.Readiness.CoverResources))
	for i := range next.Readiness.CoverResources {
		resource := &next.Readiness.CoverResources[i]
		resources[resource.RowKey] = resource
	}
	oldCount, newCount := coverOccurrences(oldContents...), coverOccurrences(newContents...)
	type replacement struct {
		previous int64
		next     *int64
		path     *string
		digest   string
	}
	var replacements []replacement
	var previousIDs []int64
	for i := range next.Config.Candidates {
		row := &next.Config.Candidates[i]
		old, ok := oldRows[row.RowKey]
		resource := resources[row.RowKey]
		if !ok || old.BatchPair != row.BatchPair || resource == nil {
			continue
		}
		before, after := coverPositions(&old.Content), coverPositions(&row.Content)
		for slot, id := range after {
			oldID := *before[slot]
			if oldCount[oldID] != 1 || newCount[*id] != 1 || newCount[oldID] > 0 || resource.CoverDigests[slot] == "" {
				continue
			}
			replacements = append(replacements, replacement{oldID, id, positions[slot](resource), resource.CoverDigests[slot]})
			previousIDs = append(previousIDs, oldID)
		}
	}
	if len(replacements) == 0 {
		return nil
	}
	newIDs := make([]int64, 0, len(newCount))
	for id := range newCount {
		newIDs = append(newIDs, id)
	}
	slices.Sort(newIDs)
	if err := lockCoverCandidates(tx, previousIDs, newIDs); err != nil {
		return err
	}
	for _, item := range replacements {
		file, err := s.keepCoverID(tx, next.OperatorID, item.previous, *item.next, item.digest, 0, prior.ID)
		if err != nil {
			return err
		}
		if file.ID != 0 {
			*item.next = file.ID
			*item.path = files.AccessPath(file)
		}
	}
	return nil
}
