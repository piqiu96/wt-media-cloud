package files

import (
	"context"
	"time"

	hertzapp "github.com/cloudwego/hertz/pkg/app"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	fileservice "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	api "github.com/wt-media/wt-media-cloud/internal/shared/api"
)

func SavePublicationCrop(ctx context.Context, c *hertzapp.RequestContext) {
	actor, ok := middleware.AuthenticateRequest(c)
	if !ok {
		return
	}
	form, err := c.MultipartForm()
	if err != nil {
		fail(c, fileservice.ErrInvalid)
		return
	}
	defer form.RemoveAll()
	files, keys, slots := form.File["file"], form.Value["draft_key"], form.Value["slot"]
	if len(files) != 1 || len(keys) != 1 || len(slots) != 1 {
		fail(c, fileservice.ErrInvalid)
		return
	}
	if files[0].Size > fileservice.PublicationCoverMaxBytes {
		fail(c, fileservice.ErrTooLarge)
		return
	}
	body, err := files[0].Open()
	if err != nil {
		fail(c, err)
		return
	}
	defer body.Close()
	s, ok := wired(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	result, err := s.SavePublicationCrop(ctx, actor, keys[0], slots[0], body)
	if err != nil {
		fail(c, err)
		return
	}
	api.Success(c, result)
}

func Read(_ context.Context, c *hertzapp.RequestContext) {
	actor, ok := middleware.AuthenticateRequest(c)
	if !ok {
		return
	}
	id, ok := fileID(c)
	if !ok {
		return
	}
	s, ok := wired(c)
	if !ok {
		return
	}
	row, err := s.ReadView(actor, id)
	if err != nil {
		fail(c, err)
		return
	}
	api.Success(c, row)
}
