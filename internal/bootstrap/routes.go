package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	hertzapp "github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/middleware"
	"github.com/wt-media/wt-media-cloud/internal/modules/cloudagent"
	"github.com/wt-media/wt-media-cloud/internal/modules/contentpool"
	"github.com/wt-media/wt-media-cloud/internal/modules/files"
	filerepo "github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	fileservice "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/filetransfer"
	"github.com/wt-media/wt-media-cloud/internal/modules/identity"
	identityservice "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/image"
	imagemodel "github.com/wt-media/wt-media-cloud/internal/modules/image/model"
	imageservice "github.com/wt-media/wt-media-cloud/internal/modules/image/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/interaction"
	"github.com/wt-media/wt-media-cloud/internal/modules/localagent"
	"github.com/wt-media/wt-media-cloud/internal/modules/mediaaccount"
	"github.com/wt-media/wt-media-cloud/internal/modules/production"
	productionservice "github.com/wt-media/wt-media-cloud/internal/modules/production/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/profilebinding"
	profileservice "github.com/wt-media/wt-media-cloud/internal/modules/profilebinding/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/proxy"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish"
	publishservice "github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work"
	workservice "github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	api "github.com/wt-media/wt-media-cloud/internal/shared/api"
	"gorm.io/gorm"
)

func registerRoutes(engine *server.Hertz) error {
	engine.Use(middleware.LocalDesktopCORS())
	engine.Use(middleware.RequestContext())
	engine.Use(middleware.IdentityContext())
	registerHealthRoutes(engine)

	cfg := config.Get()
	if err := bootstrapIdentity(cfg.App.InitialAdmin.Username, cfg.App.InitialAdmin.Password); err != nil {
		return err
	}
	registerModuleRoutes(engine)
	paths := config.GetRuntimePaths()
	return registerCloudWeb(engine, paths.Web)
}

// registerModuleRoutes 只安装各模块的 HTTP 路由。
//
// 单独拆出来是为了让测试能拿到完整模块列表：registerRoutes 会读配置并初始化管理员，
// 从它入口断言就等于在断言数据库。这里漏掉一个模块，它所有的路由都会 404，没有其他症状。
func registerModuleRoutes(engine *server.Hertz) {
	profileservice.SetReferenceCheck(publishservice.CheckProfileReferences)
	cloudagent.RegisterRoutes(engine)
	identity.RegisterRoutes(engine)
	localagent.RegisterRoutes(engine)
	profilebinding.RegisterRoutes(engine)
	mediaaccount.RegisterRoutes(engine)
	proxy.RegisterRoutes(engine)
	contentpool.RegisterRoutes(engine)
	production.RegisterRoutes(engine)
	filetransfer.RegisterRoutes(engine)
	ConfigureFileReferences()
	files.RegisterRoutes(engine)
	image.RegisterRoutes(engine)
	publish.RegisterRoutes(engine)
	workservice.SetReplicationPublisher(replicationPublisher{})
	work.RegisterRoutes(engine)
	interaction.RegisterTaskRoutes(engine)
	interaction.RegisterAgentRoutes(engine)
	interaction.RegisterCommentRoutes(engine, nil)
	interaction.RegisterTemplateRoutes(engine)
}

func bootstrapIdentity(username, password string) error {
	if username == "" && password == "" {
		return nil
	}
	if username == "" || password == "" {
		return errors.New("both initial admin username and password are required")
	}
	_, err := identityservice.BootstrapAdmin(username, password)
	if errors.Is(err, identityservice.ErrBootstrapUnavailable) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("bootstrap initial admin: %w", err)
	}
	return nil
}

func registerHealthRoutes(h *server.Hertz) {
	h.GET("/healthz", func(_ context.Context, c *hertzapp.RequestContext) { c.String(consts.StatusOK, "ok") })
	h.GET("/api/v1/health", func(_ context.Context, c *hertzapp.RequestContext) {
		api.Success(c, map[string]string{"status": "ok"})
	})
}

// ConfigureFileReferences injects the same provider checks into HTTP and Worker processes.
func ConfigureFileReferences() {
	check := func(tx *gorm.DB, id int64, includePublications bool) error {
		for _, source := range []struct {
			name        string
			check       func(*gorm.DB, int64) error
			publication bool
		}{
			{"图片库、模板或封面底图", imageservice.CheckFileReferences, false},
			{"合成策略", productionservice.CheckStrategyFileReferences, false},
			{"成片封面", productionservice.CheckOutputFileReferences, false},
			{"发布任务、批次或执行记录", publishservice.CheckFileReferences, true},
			{"已发布作品", workservice.CheckFileReferences, false},
			{"复刻任务", workservice.CheckReplicationFileReferences, false},
		} {
			if source.publication && !includePublications {
				continue
			}
			if e := source.check(tx, id); e != nil {
				if errors.Is(e, fileservice.ErrInUse) {
					return &filerepo.ReferenceError{Reason: source.name}
				}
				return e
			}
		}
		return nil
	}
	fileservice.SetReferenceCheck(func(tx *gorm.DB, id int64) error { return check(tx, id, true) })
	fileservice.SetNonPublicationReferenceCheck(func(tx *gorm.DB, id int64) error { return check(tx, id, false) })
	imageservice.SetReferenceProvider(func(tx *gorm.DB, id int64) error {
		if e := imageservice.CheckArtworkFileReferences(tx, id); e != nil {
			return e
		}
		if e := imageservice.CheckTemplateFileReferences(tx, id); e != nil {
			return e
		}
		if e := productionservice.CheckStrategyFileReferences(tx, id); e != nil {
			return e
		}
		if e := productionservice.CheckOutputFileReferences(tx, id); e != nil {
			return e
		}
		if e := publishservice.CheckFileReferences(tx, id); e != nil {
			return e
		}
		if e := workservice.CheckFileReferences(tx, id); e != nil {
			return e
		}
		return workservice.CheckReplicationFileReferences(tx, id)
	}, func(a identityservice.PublicUser, id int64) ([]imagemodel.Reference, error) {
		rows, e := publishservice.ListFileReference(a, id)
		if e != nil {
			return nil, e
		}
		out, e := imageservice.ListTemplateFileReference(a, id)
		if e != nil {
			return nil, e
		}
		artwork, e := imageservice.ListArtworkFileReference(a, id)
		if e != nil {
			return nil, e
		}
		out = append(out, artwork...)
		for _, row := range rows {
			out = append(out, imagemodel.Reference{Kind: row.Kind, ID: row.ID})
		}
		outputIDs, e := productionservice.ListOutputFileReference(a, id)
		if e != nil {
			return nil, e
		}
		for _, outputID := range outputIDs {
			out = append(out, imagemodel.Reference{Kind: "composite_output", ID: outputID})
		}
		workIDs, e := workservice.ListWorkFileReferences(a, id)
		if e != nil {
			return nil, e
		}
		for _, workID := range workIDs {
			out = append(out, imagemodel.Reference{Kind: "work", ID: strconv.FormatUint(workID, 10)})
		}
		replicationIDs, e := workservice.ListReplicationFileReferences(a, id)
		if e != nil {
			return nil, e
		}
		for _, replicationID := range replicationIDs {
			out = append(out, imagemodel.Reference{Kind: "work_replication", ID: strconv.FormatUint(replicationID, 10)})
		}
		return out, nil
	})
}
