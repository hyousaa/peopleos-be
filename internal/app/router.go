package app

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
)

func NewRouter(cfg config.Config, logger *slog.Logger) *gin.Engine {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("logger", logger)
		c.Next()
	})
	r.Use(httpx.RequestID(), gin.Recovery())
	r.GET("/healthz", httpx.Health)
	return r
}
