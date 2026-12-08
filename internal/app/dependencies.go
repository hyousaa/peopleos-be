package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	rolehttp "github.com/hyousaa/peopleos-be/internal/modules/authorization/adapter/http"
	authpostgres "github.com/hyousaa/peopleos-be/internal/modules/authorization/adapter/postgres"
	authport "github.com/hyousaa/peopleos-be/internal/modules/authorization/port"
	authusecase "github.com/hyousaa/peopleos-be/internal/modules/authorization/usecase"
	httpadapter "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/http"
	identitypassword "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/password"
	identitypostgres "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/postgres"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
)

type Dependencies struct {
	Config        config.Config
	Logger        *slog.Logger
	DB            database.Querier
	Transactor    database.Transactor
	Login         *usecase.LoginService
	Sessions      *usecase.SessionService
	Me            *usecase.MeService
	Reset         *usecase.ResetService
	UserAdmin     *usecase.UserService
	Handler       *httpadapter.Handler
	Checker       authport.PermissionChecker
	Roles         *authusecase.RoleService
	RoleHandler   *rolehttp.Handler
	Authenticator SessionAuthenticator
}

type sessionAuthenticator struct {
	sessions   *usecase.SessionService
	db         database.Querier
	cookieName string
}

func (a sessionAuthenticator) CookieName() string {
	return a.cookieName
}

func (a sessionAuthenticator) Authenticate(ctx context.Context, raw string) (requestctx.Principal, error) {
	session, user, err := a.sessions.Authenticate(ctx, a.db, raw)
	if err != nil {
		return requestctx.Principal{}, err
	}
	return requestctx.Principal{UserID: user.ID, TenantID: session.TenantID, SessionID: session.ID}, nil
}

func NewDependencies(cfg config.Config, logger *slog.Logger, pool *pgxpool.Pool) *Dependencies {
	clk := clock.Real{}
	users := identitypostgres.NewUserRepository()
	sessionRepo := identitypostgres.NewSessionRepository()
	idle, absolute := 30*time.Minute, 12*time.Hour
	if cfg.SessionIdleTimeout > 0 {
		idle = cfg.SessionIdleTimeout
	}
	if cfg.SessionAbsoluteTimeout > 0 {
		absolute = cfg.SessionAbsoluteTimeout
	}
	sessions := usecase.NewSessionService(sessionRepo, users, clk, idle, absolute)
	maxFailures, lockout := cfg.LoginMaxFailures, cfg.LoginLockout
	if maxFailures == 0 {
		maxFailures = 5
	}
	if lockout == 0 {
		lockout = 15 * time.Minute
	}
	login := usecase.NewLoginService(users, sessions, identitypassword.NewArgon2id(), auditpostgres.NewWriter(clk), clk, maxFailures, lockout)
	resetTTL := cfg.ResetTokenTTL
	if resetTTL == 0 {
		resetTTL = 30 * time.Minute
	}
	resets := usecase.NewResetService(users, identitypostgres.NewResetRepository(), identitypassword.NewArgon2id(), sessions, auditpostgres.NewWriter(clk), clk, resetTTL)
	tx := database.NewTransactor(pool)
	checker := authpostgres.NewPermissionChecker(pool)
	roleReader := authpostgres.NewRoleReader(pool)
	me := usecase.NewMeService(users, roleReader)
	userAdmin := usecase.NewUserService(users, roleReader, identitypostgres.NewEmployeeRepository(), identitypassword.NewArgon2id(), sessions, auditpostgres.NewWriter(clk), tx)
	roles := authusecase.NewRoleService(authpostgres.NewRoleRepository(), auditpostgres.NewWriter(clk), tx)
	roleHandler := rolehttp.NewHandler(roles)
	cookieName := cfg.SessionCookieName
	if cookieName == "" {
		cookieName = "peopleos_session"
	}
	cfg.SessionCookieName = cookieName
	return &Dependencies{
		Config:        cfg,
		Logger:        logger,
		DB:            pool,
		Transactor:    tx,
		Login:         login,
		Sessions:      sessions,
		Me:            me,
		Reset:         resets,
		UserAdmin:     userAdmin,
		Handler:       httpadapter.NewHandler(login, sessions, me, resets, userAdmin, checker, tx, pool, cfg),
		Checker:       checker,
		Roles:         roles,
		RoleHandler:   roleHandler,
		Authenticator: sessionAuthenticator{sessions: sessions, db: pool, cookieName: cookieName},
	}
}

func NewAPIRouter(deps *Dependencies) *gin.Engine {
	r := NewRouter(deps.Config, deps.Logger)
	r.Use(TenantGuard(deps.Logger))
	api := r.Group("/api/v1")
	api.POST("/auth/login", deps.Handler.Login)
	api.POST("/auth/logout", RequireSession(deps.Authenticator), deps.Handler.Logout)
	api.POST("/auth/password-reset", deps.Handler.RequestReset)
	api.POST("/auth/password-reset/confirm", deps.Handler.ConfirmReset)
	api.GET("/me", RequireSession(deps.Authenticator), deps.Handler.Me)
	api.POST("/roles", RequireSession(deps.Authenticator), RequirePermission(deps.Checker, "role:create"), deps.RoleHandler.Create)
	api.PATCH("/roles/:id", RequireSession(deps.Authenticator), RequirePermission(deps.Checker, "role:update"), deps.RoleHandler.Update)
	api.DELETE("/roles/:id", RequireSession(deps.Authenticator), RequirePermission(deps.Checker, "role:update"), deps.RoleHandler.Delete)
	api.PUT("/roles/:id/permissions", RequireSession(deps.Authenticator), RequirePermission(deps.Checker, "role:update"), deps.RoleHandler.ReplacePermissions)
	api.GET("/permissions", RequireSession(deps.Authenticator), RequirePermission(deps.Checker, "role:read"), deps.RoleHandler.Permissions)
	api.GET("/users", RequireSession(deps.Authenticator), RequirePermission(deps.Checker, "user:read"), deps.Handler.ListUsers)
	api.POST("/users", RequireSession(deps.Authenticator), RequirePermission(deps.Checker, "user:create"), deps.Handler.CreateUser)
	api.PATCH("/users/:id", RequireSession(deps.Authenticator), RequirePermission(deps.Checker, "user:update"), deps.Handler.UpdateUser)
	return r
}
