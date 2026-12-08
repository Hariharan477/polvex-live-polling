package router

import (
	"strings"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/handlers"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/middleware"
	"github.com/gin-gonic/gin"
)

// NewRouter initializes the Gin engine with middleware and versioned API routes.
func NewRouter(cfg *config.Config, healthHandler *handlers.HealthHandler) *gin.Engine {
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
	{
		v1.GET("/health", healthHandler.GetHealth)
		v1.GET("/ready", healthHandler.GetReady)
	}

	return engine
}
