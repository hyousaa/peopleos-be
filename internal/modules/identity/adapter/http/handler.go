package httpadapter

import (
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/hyousaa/peopleos-be/internal/modules/identity/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type Handler struct {
	login    *usecase.LoginService
	sessions *usecase.SessionService
	me       *usecase.MeService
	resets   *usecase.ResetService
	tx       database.Transactor
	db       database.Querier
	cfg      config.Config
}

func NewHandler(login *usecase.LoginService, sessions *usecase.SessionService, me *usecase.MeService, resets *usecase.ResetService, tx database.Transactor, db database.Querier, cfg config.Config) *Handler {
	return &Handler{login: login, sessions: sessions, me: me, resets: resets, tx: tx, db: db, cfg: cfg}
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "email and password are required")
		return
	}
	var raw string
	var user domain.User
	err := h.tx.WithinTx(c.Request.Context(), func(q database.Querier) error {
		var loginErr error
		raw, user, loginErr = h.login.Login(c.Request.Context(), q, req.Email, req.Password, net.ParseIP(c.ClientIP()), c.GetString("request_id"))
		return loginErr
	})
	if errors.Is(err, domain.ErrInvalidCredentials) {
		httpx.WriteError(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid credentials")
		return
	}
	if err != nil {
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(h.cfg.SessionCookieName, raw, int(12*time.Hour/time.Second), "/", "", h.cfg.CookieSecure, true)
	c.JSON(http.StatusOK, LoginResponse{User: userDTO(user.ID, user.TenantID, user.Email, user.State, nil, nil)})
}

func (h *Handler) Logout(c *gin.Context) {
	raw, err := c.Cookie(h.cfg.SessionCookieName)
	if err != nil {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	if err := h.sessions.Revoke(c.Request.Context(), h.db, raw); err != nil {
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	c.SetCookie(h.cfg.SessionCookieName, "", -1, "/", "", h.cfg.CookieSecure, true)
	c.Status(http.StatusNoContent)
}

func (h *Handler) Me(c *gin.Context) {
	principal, ok := requestctx.Get(c.Request.Context())
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHENTICATED", "authentication required")
		return
	}
	view, err := h.me.Get(c.Request.Context(), h.db, principal.TenantID, principal.UserID)
	if err != nil {
		httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "user not found")
		return
	}
	c.JSON(http.StatusOK, userDTO(view.ID, view.TenantID, view.Email, view.State, view.Roles, view.Permissions))
}

func (h *Handler) RequestReset(c *gin.Context) {
	var req ResetIssueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "email is required")
		return
	}
	var token string
	var issued bool
	err := h.tx.WithinTx(c.Request.Context(), func(q database.Querier) error {
		var issueErr error
		token, issued, issueErr = h.resets.Issue(c.Request.Context(), q, req.Email, c.GetString("request_id"), net.ParseIP(c.ClientIP()))
		return issueErr
	})
	if err != nil {
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	body := ResetIssueResponse{Status: "accepted"}
	if issued && h.cfg.ExposeResetToken {
		body.ResetToken = token
	}
	c.JSON(http.StatusAccepted, body)
}

func (h *Handler) ConfirmReset(c *gin.Context) {
	var req ResetConfirmRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "token and new_password are required")
		return
	}
	err := h.tx.WithinTx(c.Request.Context(), func(q database.Querier) error {
		return h.resets.Confirm(c.Request.Context(), q, req.Token, req.NewPassword, c.GetString("request_id"))
	})
	switch {
	case errors.Is(err, domain.ErrWeakPassword):
		httpx.WriteError(c, http.StatusUnprocessableEntity, "WEAK_PASSWORD", "password does not meet the policy")
		return
	case errors.Is(err, domain.ErrInvalidResetToken):
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_RESET_TOKEN", "invalid or expired reset token")
		return
	case err != nil:
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
		return
	}
	c.Status(http.StatusNoContent)
}
