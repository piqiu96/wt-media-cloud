package files

import (
	"context"

	hertzapp "github.com/cloudwego/hertz/pkg/app"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	api "github.com/wt-media/wt-media-cloud/internal/shared/api"
)

func DeleteVideo(ctx context.Context, c *hertzapp.RequestContext) {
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
	if err := s.DeleteVideo(ctx, actor, id); err != nil {
		fail(c, err)
		return
	}
	api.Success(c, map[string]bool{"removed": true})
}
