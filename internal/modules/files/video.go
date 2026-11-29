package files

import (
	"context"

	hertzapp "github.com/cloudwego/hertz/pkg/app"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	fileservice "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	api "github.com/wt-media/wt-media-cloud/internal/shared/api"
)

func RegisterVideo(_ context.Context, c *hertzapp.RequestContext) {
	actor, ok := middleware.AuthenticateRequest(c)
	if !ok {
		return
	}
	var in struct {
		FileID int64 `json:"file_id"`
	}
	if e := c.BindJSON(&in); e != nil || in.FileID <= 0 {
		fail(c, fileservice.ErrInvalid)
		return
	}
	s, ok := wired(c)
	if !ok {
		return
	}
	item, err := s.RegisterVideo(actor, in.FileID)
	if err != nil {
		fail(c, err)
		return
	}
	api.Success(c, item)
}

func UnregisterVideo(_ context.Context, c *hertzapp.RequestContext) {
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
	if err := s.UnregisterVideo(actor, id); err != nil {
		fail(c, err)
		return
	}
	api.Success(c, map[string]bool{"removed": true})
}
