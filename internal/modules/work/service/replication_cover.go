package service

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"

	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/image/render"
	images "github.com/wt-media/wt-media-cloud/internal/modules/image/service"
)

var (
	ErrReplicationCoverTemplate = errors.New("请选择已发布且与目标平台封面比例匹配的模板")
	errReplicationCoverInvalid  = errors.Join(ErrInvalid, ErrReplicationCoverTemplate)
)

type ReplicationCoverTemplate struct {
	ID                uint64
	PublishedRevision uint32
	Document          render.Document
	Slots             [2]string
}

// 复刻保存、启动及渲染共享已发布画布与发布封面规格的校验。
func ReadReplicationCoverTemplate(a identity.PublicUser, id uint64, category int64, platform string) (ReplicationCoverTemplate, error) {
	var cover ReplicationCoverTemplate
	template, err := images.WiredTemplate().GetCoverTemplate(a, id)
	if errors.Is(err, images.ErrNotFound) {
		return cover, errReplicationCoverInvalid
	}
	if err != nil {
		return cover, err
	}
	if !template.Enabled || template.PublishedRevision == 0 ||
		len(template.CategoryIDs) > 0 && !slices.Contains(template.CategoryIDs, strconv.FormatInt(category, 10)) ||
		len(template.PlatformCodes) > 0 && !slices.Contains(template.PlatformCodes, platform) {
		return cover, errReplicationCoverInvalid
	}
	if err := json.Unmarshal(template.PublishedConfig, &cover.Document); err != nil ||
		cover.Document.Width != template.CanvasWidth || cover.Document.Height != template.CanvasHeight ||
		render.ValidateDraft(cover.Document) != nil {
		return cover, errReplicationCoverInvalid
	}
	switch platform {
	case "baidu":
		cover.Slots = [2]string{"baidu-landscape", "baidu-portrait"}
	case "bilibili":
		cover.Slots = [2]string{"bilibili-feed", "bilibili-space"}
	default:
		return cover, errReplicationCoverInvalid
	}
	for _, slot := range cover.Slots {
		spec, _ := files.PublicationCoverSlot(slot)
		if cover.Document.Width*spec.Height == cover.Document.Height*spec.Width {
			cover.ID, cover.PublishedRevision = template.ID, template.PublishedRevision
			return cover, nil
		}
	}
	return cover, errReplicationCoverInvalid
}

func ValidateReplicationBackgroundAsset(a identity.PublicUser, assetID uint64, category int64) error {
	if assetID == 0 {
		return nil
	}
	asset, err := images.Wired().GetImageAsset(a, assetID)
	if errors.Is(err, images.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !asset.Enabled || !asset.AllowAsBackground {
		return ErrInvalid
	}
	if category > 0 && len(asset.CategoryIDs) > 0 && !slices.Contains(asset.CategoryIDs, strconv.FormatInt(category, 10)) {
		return ErrInvalid
	}
	return nil
}
