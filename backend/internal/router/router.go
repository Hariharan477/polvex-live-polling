package router

import (
	"strings"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/handlers"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/middleware"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// NewRouter initializes the Gin engine with middleware and versioned API routes.
func NewRouter(
	cfg *config.Config,
	healthHandler *handlers.HealthHandler,
	authHandler *handlers.AuthHandler,
	authService services.AuthService,
	pollHandler *handlers.PollHandler,
) *gin.Engine {
	switch strings.ToLower(cfg.AppEnv) {
	case "production":
		gin.SetMode(gin.ReleaseMode)
	case "test":
		gin.SetMode(gin.TestMode)
	default:
		gin.SetMode(gin.DebugMode)
	}

	engine := gin.New()
	engine.HandleMethodNotAllowed = true

	engine.Use(gin.Logger())
	engine.Use(middleware.JSONRecovery())
	engine.Use(middleware.CORS(cfg.CORSAllowedOrigins))

	engine.NoRoute(middleware.NotFoundHandler())
	engine.NoMethod(middleware.MethodNotAllowedHandler())

	v1 := engine.Group("/api/v1")
	v1.Use(middleware.CSRFProtection(cfg.CORSAllowedOrigins, cfg.Auth.CookieName, cfg.Auth.CSRFCookieName))
	{
		v1.GET("/health", healthHandler.GetHealth)
		v1.GET("/ready", healthHandler.GetReady)

		if authHandler != nil && authService != nil {
			authGroup := v1.Group("/auth")
			{
				authGroup.POST("/register", authHandler.Register)
				authGroup.POST("/login", authHandler.Login)
				authGroup.POST("/google", authHandler.GoogleLogin)
				authGroup.POST("/logout", authHandler.Logout)
				authGroup.GET("/me", middleware.RequireAuth(authService, cfg.Auth.CookieName), authHandler.Me)
			}
		}

		if pollHandler != nil && authService != nil {
			pollsGroup := v1.Group("/polls")
			{
				pollsGroup.GET("/share/:shareId", pollHandler.GetByShareID)

				protectedPolls := pollsGroup.Group("")
				protectedPolls.Use(middleware.RequireAuth(authService, cfg.Auth.CookieName))
				{
					protectedPolls.POST("", pollHandler.Create)
					protectedPolls.GET("", pollHandler.ListMine)
					protectedPolls.GET("/:id", pollHandler.GetByID)
					protectedPolls.PATCH("/:id", pollHandler.Update)
					protectedPolls.PATCH("/:id/close", pollHandler.Close)
				}
			}
		}
	}

	return engine
}
