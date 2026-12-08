package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

const maxGuardBody = 1 << 20

type SessionAuthenticator interface {
	CookieName() string
	Authenticate(ctx context.Context, raw string) (requestctx.Principal, error)
}

func RequireSession(authenticator SessionAuthenticator) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, err := c.Cookie(authenticator.CookieName())
		if err != nil {
			httpx.WriteError(c, 401, "UNAUTHENTICATED", "authentication required")
			c.Abort()
			return
		}
		principal, err := authenticator.Authenticate(c.Request.Context(), raw)
		if err != nil {
			httpx.WriteError(c, 401, "UNAUTHENTICATED", "authentication required")
			c.Abort()
			return
		}
		c.Request = c.Request.WithContext(requestctx.Set(c.Request.Context(), principal))
		c.Next()
	}
}

func TenantGuard(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		forced := false
		if _, ok := c.GetQuery("tenant_id"); ok {
			forced = true
		}
		if c.Request.Body != nil && strings.Contains(c.GetHeader("Content-Type"), "json") {
			data, err := io.ReadAll(io.LimitReader(c.Request.Body, maxGuardBody+1))
			c.Request.Body = io.NopCloser(bytes.NewReader(data))
			if err == nil && len(data) <= maxGuardBody {
				var payload map[string]json.RawMessage
				if json.Unmarshal(data, &payload) == nil {
					if _, ok := payload["tenant_id"]; ok {
						forced = true
					}
				}
			}
		}
		if forced {
			logger.Info("client_tenant_ignored", "request_id", c.GetString("request_id"))
		}
		c.Next()
	}
}
