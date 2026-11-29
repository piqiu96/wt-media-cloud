package files

import (
	"context"
	"strings"

	hertzapp "github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	fileservice "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
)

func Thumbnail(ctx context.Context, c *hertzapp.RequestContext) {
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
	file, err := s.Read(actor, id)
	if err != nil {
		fail(c, err)
		return
	}
	ServeThumbnail(ctx, c, s, file)
}

// ServeThumbnail accepts a file after the caller has enforced business scope.
func ServeThumbnail(ctx context.Context, c *hertzapp.RequestContext, s *fileservice.Service, file model.File) {
	c.Header("Cache-Control", "private, no-cache")
	c.Header("Vary", "Cookie, X-Session-Token, Origin")
	c.Header("X-Content-Type-Options", "nosniff")
	info, err := s.ThumbnailInfo(ctx, file)
	if err != nil {
		fail(c, err)
		return
	}
	if info.ETag != "" {
		etag := "\"" + strings.Trim(info.ETag, "\"") + "\""
		c.Header("ETag", etag)
		for _, candidate := range strings.Split(string(c.Request.Header.Peek("If-None-Match")), ",") {
			candidate = strings.TrimSpace(candidate)
			if strings.TrimPrefix(candidate, "W/") == etag || candidate == "*" {
				c.SetStatusCode(consts.StatusNotModified)
				return
			}
		}
	}
	body, err := s.OpenThumbnail(ctx, info)
	if err != nil {
		fail(c, err)
		return
	}
	c.SetContentType("image/webp")
	c.SetBodyStream(body, int(info.Size))
}
