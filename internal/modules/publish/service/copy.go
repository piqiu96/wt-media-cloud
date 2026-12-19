package service

import (
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

func (s *RecoveryService) Copy(actor identity.PublicUser, id, revision uint64) (model.PublicationCopy, error) {
	if !canExecutePublication(actor) {
		return model.PublicationCopy{}, ErrNotFound
	}
	v, err := s.readable(actor, id)
	if err != nil {
		return model.PublicationCopy{}, err
	}
	if !ownsPublication(actor, v) {
		return model.PublicationCopy{}, ErrNotFound
	}
	if revision == 0 {
		return model.PublicationCopy{}, ErrInvalid
	}
	if v.Revision != revision {
		return model.PublicationCopy{}, &ConflictError{TaskID: v.ID, Revision: v.Revision}
	}
	c := copyCandidateContent(v.Content)
	content := model.CopyContent{
		Title:       c.Title,
		Bilibili:    c.Bilibili,
		Description: c.Description,
		Topics:      c.Topics,
		Declaration: c.Declaration,
	}
	switch v.Status {
	case model.StatusCancelled:
		// 已终止任务已释放成片硬占用，复用带入原成片与原封面。
		content.CoverFileID = v.Content.CoverFileID
		content.PortraitCoverFileID = v.Content.PortraitCoverFileID
		content.SpaceCoverFileID = v.Content.SpaceCoverFileID
		content.CoverCrop, content.PortraitCoverCrop, content.SpaceCoverCrop = v.Content.CoverCrop, v.Content.PortraitCoverCrop, v.Content.SpaceCoverCrop
		content.CoverRender = v.Content.CoverRender
		content.PortraitCoverRender = v.Content.PortraitCoverRender
		content.SpaceCoverRender = v.Content.SpaceCoverRender
		return model.PublicationCopy{
			Platform:          v.Platform,
			CategoryID:        v.CategoryID,
			CompositeOutputID: v.CompositeOutputID,
			Content:           content,
		}, nil
	case model.StatusPublished:
		// 已发布任务复用仅带入文案/标签/分区配置，置空原成片与封面。
		return model.PublicationCopy{
			Platform:   v.Platform,
			CategoryID: v.CategoryID,
			Content:    content,
		}, nil
	default:
		return model.PublicationCopy{}, ErrConflict
	}
}
