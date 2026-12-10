package files

import (
	"context"
	"errors"
	"strconv"

	hertzapp "github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	fileservice "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	api "github.com/wt-media/wt-media-cloud/internal/shared/api"
)

func RegisterRoutes(h *server.Hertz) {
	h.GET("/api/v1/files", List)
	h.GET("/api/v1/video-library", ListVideos)
	h.POST("/api/v1/video-library", RegisterVideo)
	h.DELETE("/api/v1/video-library/:file_id", UnregisterVideo)
	h.POST("/api/v1/files", Upload)
	h.POST("/api/v1/files/publication-cover-crop", SavePublicationCrop)
	h.GET("/api/v1/files/:file_id", Read)
	h.GET("/api/v1/files/:file_id/thumbnail", Thumbnail)
	h.GET("/api/v1/files/:file_id/usage", Usage)
	h.PATCH("/api/v1/files/:file_id", Rename)
	h.DELETE("/api/v1/files/:file_id", Delete)
	h.GET("/api/v1/file-resources/:token", Resource)
	h.GET("/api/v1/file-resources/:token/image", ImageBytes)
	h.GET("/api/v1/file-access/:file_id/:expires/:signature", ProtectedResource)
	h.GET("/api/v1/file-access/:file_id/:expires/:signature/image", ProtectedImageBytes)
}
func fail(c *hertzapp.RequestContext, err error) {
	var dimensions *fileservice.CoverDimensionsError
	switch {
	case errors.As(err, &dimensions):
		api.FailureNamed(c, consts.StatusBadRequest, 17001, dimensions.Error(), "file_invalid")
	case errors.Is(err, fileservice.ErrInvalid):
		api.FailureNamed(c, consts.StatusBadRequest, 17001, "请填写有效文件名并选择可读取的图片或视频", "file_invalid")
	case errors.Is(err, fileservice.ErrInUse):
		message := "文件正在被使用，不能删除"
		var referenced *fileservice.ReferenceError
		if errors.As(err, &referenced) {
			message = referenced.Error()
		}
		api.FailureNamed(c, consts.StatusConflict, 17006, message, "file_in_use")
	case errors.Is(err, fileservice.ErrTooLarge):
		api.FailureNamed(c, consts.StatusRequestEntityTooLarge, 17002, "文件超过上传大小限制", "file_too_large")
	case errors.Is(err, fileservice.ErrNotFound):
		api.FailureNamed(c, consts.StatusNotFound, 17003, "文件不存在或没有访问权限", "file_not_found")
	case errors.Is(err, fileservice.ErrPrivateStorageUnavailable):
		api.FailureNamed(c, consts.StatusServiceUnavailable, 17005, "发布封面的私有存储配置未就绪，请联系管理员", "file_unavailable")
	case errors.Is(err, fileservice.ErrForbidden):
		api.FailureNamed(c, consts.StatusForbidden, 17004, "没有权限操作文件", "file_forbidden")
	default:
		api.FailureNamed(c, consts.StatusServiceUnavailable, 17005, "文件操作暂未完成，请稍后重试", "file_unavailable")
	}
}
func wired(c *hertzapp.RequestContext) (*fileservice.Service, bool) {
	s, err := fileservice.Wired()
	if err != nil {
		fail(c, err)
		return nil, false
	}
	return s, true
}
func fileID(c *hertzapp.RequestContext) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("file_id"), 10, 64)
	if err != nil || id <= 0 {
		fail(c, fileservice.ErrInvalid)
		return 0, false
	}
	return id, true
}
func List(_ context.Context, c *hertzapp.RequestContext)       { list(c, false) }
func ListVideos(_ context.Context, c *hertzapp.RequestContext) { list(c, true) }

func list(c *hertzapp.RequestContext, videos bool) {
	actor, ok := middleware.AuthenticateRequest(c)
	if !ok {
		return
	}
	s, ok := wired(c)
	if !ok {
		return
	}
	page, size := 1, 20
	for key, target := range map[string]*int{"page": &page, "page_size": &size} {
		if raw := c.Query(key); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil {
				fail(c, fileservice.ErrInvalid)
				return
			}
			*target = v
		}
	}
	var items []filemodel.FileView
	var total int64
	var err error
	if videos {
		items, total, err = s.ListVideos(actor, c.Query("search"), page, size)
	} else {
		items, total, err = s.ListDirectory(actor, c.Query("directory"), c.Query("type"), c.Query("search"), page, size)
	}
	if err != nil {
		fail(c, err)
		return
	}
	api.Success(c, map[string]any{"items": items, "total": total, "page": page, "page_size": size, "upload_max_bytes": s.MaxBytes, "directories": filemodel.Directories()})
}
func Upload(ctx context.Context, c *hertzapp.RequestContext) {
	actor, ok := middleware.AuthenticateRequest(c)
	if !ok {
		return
	}
	s, ok := wired(c)
	if !ok {
		return
	}
	form, err := c.MultipartForm()
	if err != nil {
		fail(c, fileservice.ErrInvalid)
		return
	}
	defer form.RemoveAll()
	files := form.File["file"]
	names := form.Value["name"]
	if len(files) != 1 || len(names) != 1 {
		fail(c, fileservice.ErrInvalid)
		return
	}
	file := files[0]
	if file.Size > s.MaxBytes {
		fail(c, fileservice.ErrTooLarge)
		return
	}
	body, err := file.Open()
	if err != nil {
		fail(c, err)
		return
	}
	defer body.Close()
	timeout := config.Get().Storage.ObjectStorage.UploadTimeout.Duration
	if timeout <= 0 {
		fail(c, errors.New("file upload timeout is not configured"))
		return
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	item, err := s.Upload(ctx, actor, names[0], file.Filename, body)
	if err != nil {
		fail(c, err)
		return
	}
	api.Created(c, item)
}
func Rename(_ context.Context, c *hertzapp.RequestContext) {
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
	var input struct {
		Name string `json:"name"`
	}
	if err := c.BindJSON(&input); err != nil {
		fail(c, fileservice.ErrInvalid)
		return
	}
	item, err := s.Rename(actor, id, input.Name)
	if err != nil {
		fail(c, err)
		return
	}
	api.Success(c, item)
}
func Usage(_ context.Context, c *hertzapp.RequestContext) {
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
	reason, err := s.DeletionUsage(actor, id)
	if err != nil {
		fail(c, err)
		return
	}
	api.Success(c, map[string]string{"reason": reason})
}

func Delete(ctx context.Context, c *hertzapp.RequestContext) {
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
	if err := s.Delete(ctx, actor, id); err != nil {
		fail(c, err)
		return
	}
	api.Success(c, map[string]bool{"deleted": true})
}
func Resource(ctx context.Context, c *hertzapp.RequestContext) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	s, ok := wired(c)
	if !ok {
		return
	}
	if err := s.CheckLegacyAccess(c.Param("token")); err != nil {
		fail(c, err)
		return
	}
	grant, err := s.Resource(ctx, c.Param("token"), c.Query("download") == "1")
	if err != nil {
		fail(c, err)
		return
	}
	c.Redirect(consts.StatusTemporaryRedirect, []byte(grant.URL))
}

// ImageBytes uses the same resource capability as preview and serves images
// from Cloud so that canvas editing does not depend on object-storage CORS.
func ImageBytes(ctx context.Context, c *hertzapp.RequestContext) {
	if _, ok := middleware.AuthenticateRequest(c); !ok {
		return
	}
	s, ok := wired(c)
	if !ok {
		return
	}
	if err := s.CheckLegacyAccess(c.Param("token")); err != nil {
		fail(c, err)
		return
	}
	file, body, err := s.OpenImage(ctx, c.Param("token"))
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.SetContentType(file.ContentType)
	c.SetBodyStream(body, int(file.SizeBytes))
}
