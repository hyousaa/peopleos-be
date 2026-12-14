package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/ratelimit"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
	"github.com/hyousaa/peopleos-be/internal/platform/telemetry"
)

func LimitAuth(limiter *ratelimit.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, retry := limiter.Allow(c.ClientIP())
		if !ok {
			c.Header("Retry-After", strconv.Itoa(retry))
			httpx.WriteError(c, 429, "RATE_LIMITED", "too many attempts, retry later")
			c.Abort()
			return
		}
		c.Next()
	}
}

func LimitUser(limiter *ratelimit.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := requestctx.Get(c.Request.Context())
		if !ok {
			c.Next()
			return
		}
		allowed, retry := limiter.Allow(principal.UserID.String())
		if !allowed {
			c.Header("Retry-After", strconv.Itoa(retry))
			httpx.WriteError(c, 429, "RATE_LIMITED", "too many writes, retry later")
			c.Abort()
			return
		}
		c.Next()
	}
}

func HTTPMetrics(metrics *telemetry.Metrics) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		status := strconv.Itoa(c.Writer.Status())
		metrics.Inc(`peopleos_http_requests_total{method="` + c.Request.Method + `",status="` + status + `"} 1`)
		metrics.Add(`peopleos_http_duration_seconds_sum{method="`+c.Request.Method+`",status="`+status+`"}`, time.Since(start).Seconds())
		metrics.Inc(`peopleos_http_duration_seconds_count{method="` + c.Request.Method + `",status="` + status + `"} 1`)
	}
}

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

type PermissionChecker interface {
	PermissionsForUser(ctx context.Context, tenantID, userID uuid.UUID) (map[string]struct{}, error)
}

func RequirePermission(checker PermissionChecker, key string) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := requestctx.Get(c.Request.Context())
		if !ok {
			httpx.WriteError(c, 401, "UNAUTHENTICATED", "authentication required")
			c.Abort()
			return
		}
		permissions, err := checker.PermissionsForUser(c.Request.Context(), principal.TenantID, principal.UserID)
		if err != nil {
			httpx.WriteError(c, 500, "INTERNAL", "internal error")
			c.Abort()
			return
		}
		if _, granted := permissions[key]; !granted {
			httpx.WriteError(c, 403, "FORBIDDEN", "permission denied")
			c.Abort()
			return
		}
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
