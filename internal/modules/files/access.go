package files

import (
	"context"

	hertzapp "github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
)

func ProtectedResource(ctx context.Context, c *hertzapp.RequestContext) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	id, ok := fileID(c)
	if !ok {
		return
	}
	svc, ok := wired(c)
	if !ok {
		return
	}
	grant, err := svc.ProtectedResource(ctx, id, c.Param("expires"), c.Param("signature"), c.Query("download") == "1")
	if err != nil {
		fail(c, err)
		return
	}
	c.Redirect(consts.StatusTemporaryRedirect, []byte(grant.URL))
}

func ProtectedImageBytes(ctx context.Context, c *hertzapp.RequestContext) {
	if _, ok := middleware.AuthenticateRequest(c); !ok {
		return
	}
	id, ok := fileID(c)
	if !ok {
		return
	}
	svc, ok := wired(c)
	if !ok {
		return
	}
	file, body, err := svc.OpenProtectedImage(ctx, id, c.Param("expires"), c.Param("signature"))
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.SetContentType(file.ContentType)
	c.SetBodyStream(body, int(file.SizeBytes))
}
