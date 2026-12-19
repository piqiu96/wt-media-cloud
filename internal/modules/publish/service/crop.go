package service

import (
	"context"
	"encoding/json"
	"errors"

	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/image/render"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
)

type cropSlot struct {
	id      *int64
	crop    *model.CoverCrop
	artwork *model.CoverRender
}

func cropSlots(p string, content *model.Content) [2]cropSlot {
	secondary := cropSlot{&content.PortraitCoverFileID, content.PortraitCoverCrop, content.PortraitCoverRender}
	if p == platform.Bilibili {
		secondary = cropSlot{&content.SpaceCoverFileID, content.SpaceCoverCrop, content.SpaceCoverRender}
	}
	return [2]cropSlot{{&content.CoverFileID, content.CoverCrop, content.CoverRender}, secondary}
}

func validCrops(p string, content model.Content) bool {
	if p == platform.Baidu && content.SpaceCoverCrop != nil || p == platform.Bilibili && content.PortraitCoverCrop != nil {
		return false
	}
	for _, slot := range cropSlots(p, &content) {
		if crop := slot.crop; crop != nil && (slot.artwork != nil || crop.SourceFileID <= 0 || *slot.id < 0 || !(render.BackgroundCrop{X: crop.X, Y: crop.Y}).Valid()) {
			return false
		}
	}
	return true
}

type cropPlan struct {
	requests []files.PublicationCrop
	targets  []*int64
	results  []filemodel.File
	resolved map[*int64]filemodel.File
	sources  map[[2]int64]filemodel.File
}

func (plan *cropPlan) prepare(ctx context.Context, svc *Service, actor identity.PublicUser, p string, category int64, content *model.Content, prior model.Content) error {
	names, _ := files.PlatformCoverSlots(p)
	previous := cropSlots(p, &prior)
	for index, slot := range cropSlots(p, content) {
		crop := slot.crop
		if crop == nil {
			continue
		}
		old := previous[index]
		spec, _ := files.PublicationCoverSlot(names[index])
		if old.crop != nil && *old.crop == *crop && *old.id > 0 && svc.SavedFile != nil {
			file, err := svc.SavedFile(ctx, *old.id)
			if err == nil && len(file.SHA256) == 64 && !previewCover(file) && verifyPlatformCoverSpec(p, file, spec.Width, spec.Height) == nil {
				if plan.resolved != nil {
					plan.resolved[slot.id] = file
				}
				*slot.id = *old.id
				continue
			}
			if err != nil && !batchResourceMissing(err) {
				return err
			}
		}
		key := [2]int64{category, crop.SourceFileID}
		source, ok := plan.sources[key]
		if !ok {
			var err error
			source, err = svc.File(ctx, actor, crop.SourceFileID, category)
			if err != nil {
				return err
			}
			if plan.sources == nil {
				plan.sources = make(map[[2]int64]filemodel.File)
			}
			plan.sources[key] = source
		}
		request := files.PublicationCrop{Source: source, Slot: names[index], BackgroundCrop: render.BackgroundCrop{X: crop.X, Y: crop.Y}}
		direct, err := request.Validate()
		if err != nil || len(source.SHA256) != 64 {
			return errors.Join(ErrInvalid, err)
		}
		if direct {
			if plan.resolved != nil {
				plan.resolved[slot.id] = source
			}
			*slot.id = source.ID
			continue
		}
		*slot.id = 0
		plan.requests = append(plan.requests, request)
		plan.targets = append(plan.targets, slot.id)
	}
	return nil
}

func (plan *cropPlan) apply(ctx context.Context, svc *Service, actor identity.PublicUser) error {
	if len(plan.requests) == 0 {
		return nil
	}
	materialize := svc.MaterializeCrops
	if materialize == nil {
		provider, err := files.Wired()
		if err != nil {
			return err
		}
		materialize = provider.MaterializePublicationCrops
	}
	results, err := materialize(ctx, actor, plan.requests)
	if err != nil {
		return err
	}
	plan.results = results
	for index, file := range results {
		*plan.targets[index] = file.ID
	}
	return nil
}

type taskCover struct {
	file     filemodel.File
	snapshot json.RawMessage
}

func (svc *Service) prepareTaskCovers(ctx context.Context, actor identity.PublicUser, p string, category, output int64, content *model.Content, prior model.Content, saved bool) ([2]taskCover, error) {
	var covers [2]taskCover
	plan := cropPlan{resolved: make(map[*int64]filemodel.File)}
	if !saved {
		if err := plan.prepare(ctx, svc, actor, p, category, content, prior); err != nil {
			return covers, err
		}
	}
	previous := cropSlots(p, &prior)
	slots := cropSlots(p, content)
	for index, slot := range slots {
		if !saved && slot.crop != nil && *slot.id == 0 {
			continue
		}
		file, ok := plan.resolved[slot.id]
		var err error
		if !ok {
			if (saved || *slot.id == *previous[index].id) && svc.SavedFile != nil {
				file, err = svc.SavedFile(ctx, *slot.id)
			} else {
				file, err = svc.File(ctx, actor, *slot.id, category)
			}
			if err != nil {
				return covers, err
			}
		}
		if len(file.SHA256) != 64 || previewCover(file) {
			return covers, ErrInvalid
		}
		if index == 0 {
			err = verifyPrimaryCover(p, file)
		} else {
			spec, _ := secondaryCoverSpec(p)
			err = verifyPlatformCoverSpec(p, file, spec.Width, spec.Height)
		}
		if err != nil {
			return covers, err
		}
		snapshot, err := verifyCoverRender(file, model.Content{CoverRender: slot.artwork}, output)
		if err != nil {
			return covers, err
		}
		covers[index] = taskCover{file, snapshot}
	}
	if err := plan.apply(ctx, svc, actor); err != nil {
		return covers, err
	}
	for index, target := range plan.targets {
		if target == slots[0].id {
			covers[0].file = plan.results[index]
		} else {
			covers[1].file = plan.results[index]
		}
	}
	return covers, nil
}
