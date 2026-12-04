package router

import (
	"Buding-Harness/internal/srv"
	"Buding-Harness/internal/store"
	"Buding-Harness/internal/web/api"
	"Buding-Harness/internal/web/middleware"
	pkgmcp "Buding-Harness/pkg/mcp"
	pkgskills "Buding-Harness/pkg/skills"

	"github.com/gin-gonic/gin"
)

// Deps 封装路由注册所需的运行时依赖。
type Deps struct {
	Store      *store.Store
	AuthSecret string
}

// Register 返回挂载健康检查与各业务模块路由组的注册函数。
func Register(deps Deps) func(*gin.Engine) {
	return func(r *gin.Engine) {
		r.GET("/health", api.HandleNoReq(api.Health))

		var (
			keySrv   *srv.APIKeyService
			verifier middleware.KeyVerifier
		)
		if deps.Store != nil {
			keySrv = srv.NewAPIKeyService(deps.Store.DB(), deps.AuthSecret)
			verifier = keySrv
		}

		v1 := r.Group("/api/v1")
		v1.Use(middleware.Auth(verifier))

		api.NewMcpApi(v1.Group("/mcp"), srv.NewMcpService(pkgmcp.Global()))
		api.NewSkillsApi(v1.Group("/skills"), srv.NewSkillsService(pkgskills.NewSkillLoader()))
		if deps.Store != nil {
			db := deps.Store.DB()
			api.NewAPIKeyApi(v1.Group("/keys", middleware.LocalOnly()), keySrv)
			api.NewModelProviderApi(v1.Group("/providers"), srv.NewModelProviderService(db))
			api.NewLLMModelApi(v1.Group("/models"), srv.NewLLMModelService(db))
			api.NewAgentApi(v1.Group("/agents"), srv.NewAgentService(db))
		}
	}
}
