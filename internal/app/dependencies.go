package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	audithttp "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/http"
	auditpostgres "github.com/hyousaa/peopleos-be/internal/modules/audit/adapter/postgres"
	auditusecase "github.com/hyousaa/peopleos-be/internal/modules/audit/usecase"
	rolehttp "github.com/hyousaa/peopleos-be/internal/modules/authorization/adapter/http"
	authpostgres "github.com/hyousaa/peopleos-be/internal/modules/authorization/adapter/postgres"
	authport "github.com/hyousaa/peopleos-be/internal/modules/authorization/port"
	authusecase "github.com/hyousaa/peopleos-be/internal/modules/authorization/usecase"
	dashhttp "github.com/hyousaa/peopleos-be/internal/modules/dashboard/adapter/http"
	dashpostgres "github.com/hyousaa/peopleos-be/internal/modules/dashboard/adapter/postgres"
	dashusecase "github.com/hyousaa/peopleos-be/internal/modules/dashboard/usecase"
	emphttp "github.com/hyousaa/peopleos-be/internal/modules/employee/adapter/http"
	emppostgres "github.com/hyousaa/peopleos-be/internal/modules/employee/adapter/postgres"
	empusecase "github.com/hyousaa/peopleos-be/internal/modules/employee/usecase"
	httpadapter "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/http"
	identitypassword "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/password"
	identitypostgres "github.com/hyousaa/peopleos-be/internal/modules/identity/adapter/postgres"
	"github.com/hyousaa/peopleos-be/internal/modules/identity/usecase"
	leavehttp "github.com/hyousaa/peopleos-be/internal/modules/leave/adapter/http"
	leavepostgres "github.com/hyousaa/peopleos-be/internal/modules/leave/adapter/postgres"
	leaveusecase "github.com/hyousaa/peopleos-be/internal/modules/leave/usecase"
	notifhttp "github.com/hyousaa/peopleos-be/internal/modules/notification/adapter/http"
	notifpostgres "github.com/hyousaa/peopleos-be/internal/modules/notification/adapter/postgres"
	notifusecase "github.com/hyousaa/peopleos-be/internal/modules/notification/usecase"
	orghttp "github.com/hyousaa/peopleos-be/internal/modules/organization/adapter/http"
	orgpostgres "github.com/hyousaa/peopleos-be/internal/modules/organization/adapter/postgres"
	orgusecase "github.com/hyousaa/peopleos-be/internal/modules/organization/usecase"
	reqhttp "github.com/hyousaa/peopleos-be/internal/modules/request/adapter/http"
	reqpostgres "github.com/hyousaa/peopleos-be/internal/modules/request/adapter/postgres"
	reqport "github.com/hyousaa/peopleos-be/internal/modules/request/port"
	requsecase "github.com/hyousaa/peopleos-be/internal/modules/request/usecase"
	wfhttp "github.com/hyousaa/peopleos-be/internal/modules/workflow/adapter/http"
	wfpostgres "github.com/hyousaa/peopleos-be/internal/modules/workflow/adapter/postgres"
	wfusecase "github.com/hyousaa/peopleos-be/internal/modules/workflow/usecase"
	"github.com/hyousaa/peopleos-be/internal/platform/clock"
	"github.com/hyousaa/peopleos-be/internal/platform/config"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/httpx"
	"github.com/hyousaa/peopleos-be/internal/platform/ratelimit"
	"github.com/hyousaa/peopleos-be/internal/platform/requestctx"
	"github.com/hyousaa/peopleos-be/internal/platform/telemetry"
)

type Dependencies struct {
	Config        config.Config
	Logger        *slog.Logger
	Pool          *pgxpool.Pool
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
	Organisation  *orgusecase.Service
	OrgHandler    *orghttp.Handler
	Employees     *empusecase.Service
	EmpHandler    *emphttp.Handler
	Workflows     *wfusecase.Service
	WfHandler     *wfhttp.Handler
	Requests      *requsecase.Service
	ReqHandler    *reqhttp.Handler
	Leaves        *leaveusecase.Service
	LeaveHandler  *leavehttp.Handler
	Notifications *notifusecase.Service
	Metrics       *telemetry.Metrics
	NotifHandler  *notifhttp.Handler
	AuditHandler  *audithttp.Handler
	DashHandler   *dashhttp.Handler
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
	emitter := telemetry.NewEmitter(logger)
	metrics := telemetry.NewMetrics()
	auditWriter := auditpostgres.NewWriter(clk, emitter)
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
	login := usecase.NewLoginService(users, sessions, identitypassword.NewArgon2id(), auditWriter, clk, maxFailures, lockout)
	resetTTL := cfg.ResetTokenTTL
	if resetTTL == 0 {
		resetTTL = 30 * time.Minute
	}
	resets := usecase.NewResetService(users, identitypostgres.NewResetRepository(), identitypassword.NewArgon2id(), sessions, auditWriter, clk, resetTTL)
	tx := database.NewTransactor(pool)
	checker := authpostgres.NewPermissionChecker(pool)
	roleReader := authpostgres.NewRoleReader(pool)
	me := usecase.NewMeService(users, roleReader)
	userAdmin := usecase.NewUserService(users, roleReader, identitypostgres.NewEmployeeRepository(), identitypassword.NewArgon2id(), sessions, auditWriter, tx)
	roles := authusecase.NewRoleService(authpostgres.NewRoleRepository(), auditWriter, tx)
	roleHandler := rolehttp.NewHandler(roles, pool)
	organisation := orgusecase.NewService(orgpostgres.NewRepository(), auditWriter, tx)
	orgHandler := orghttp.NewHandler(organisation, pool)
	workflows := wfusecase.NewService(wfpostgres.NewRepository(), auditWriter, tx)
	wfHandler := wfhttp.NewHandler(workflows, pool)
	notifications := notifusecase.NewService(notifpostgres.NewRepository())
	notifications.SetTelemetry(emitter)
	notificationHandler := notifhttp.NewHandler(notifications, pool)
	requests := requsecase.NewService(reqpostgres.NewRepository(), authpostgres.NewScopeReader(pool), auditWriter, tx)
	requests.SetNotifier(notifications)
	requests.SetTelemetry(emitter)
	reqHandler := reqhttp.NewHandler(requests, pool)
	employeeRepo := emppostgres.NewRepository()
	employees := empusecase.NewService(employeeRepo, authpostgres.NewScopeReader(pool), auditWriter, tx, requests)
	empHandler := emphttp.NewHandler(employees, pool)
	employees.SetTelemetry(emitter)
	leaveRepo := leavepostgres.NewRepository()
	leaves := leaveusecase.NewService(leaveRepo, requests, auditWriter, tx)
	leaves.SetNotifier(notifications)
	leaves.SetTelemetry(emitter)
	requests.SetEffect(reqport.Effects{
		leaveusecase.NewEffect(leaveRepo, notifications, emitter),
		empusecase.NewChangeEffect(employeeRepo, auditWriter, notifications, emitter),
	})
	leaveHandler := leavehttp.NewHandler(leaves, pool)
	identityHandler := httpadapter.NewHandler(login, sessions, me, resets, userAdmin, checker, tx, pool, cfg)
	identityHandler.SetTelemetry(emitter)
	auditReader := auditusecase.NewReader(auditpostgres.NewReader(), authpostgres.NewScopeReader(pool))
	auditHandler := audithttp.NewHandler(auditReader, pool)
	dashboard := dashusecase.NewService(dashpostgres.NewRepository(), checker, authpostgres.NewScopeReader(pool))
	dashboardHandler := dashhttp.NewHandler(dashboard, pool)
	cookieName := cfg.SessionCookieName
	if cookieName == "" {
		cookieName = "peopleos_session"
	}
	cfg.SessionCookieName = cookieName
	return &Dependencies{
		Config:        cfg,
		Logger:        logger,
		Pool:          pool,
		DB:            pool,
		Transactor:    tx,
		Login:         login,
		Sessions:      sessions,
		Me:            me,
		Reset:         resets,
		UserAdmin:     userAdmin,
		Handler:       identityHandler,
		Checker:       checker,
		Roles:         roles,
		RoleHandler:   roleHandler,
		Organisation:  organisation,
		OrgHandler:    orgHandler,
		Employees:     employees,
		EmpHandler:    empHandler,
		Workflows:     workflows,
		WfHandler:     wfHandler,
		Requests:      requests,
		ReqHandler:    reqHandler,
		Leaves:        leaves,
		LeaveHandler:  leaveHandler,
		Notifications: notifications,
		Metrics:       metrics,
		NotifHandler:  notificationHandler,
		AuditHandler:  auditHandler,
		DashHandler:   dashboardHandler,
		Authenticator: sessionAuthenticator{sessions: sessions, db: pool, cookieName: cookieName},
	}
}

func NewAPIRouter(deps *Dependencies) *gin.Engine {
	r := NewRouter(deps.Config, deps.Logger)
	r.Use(httpx.BodyLimit(deps.Config.MaxBodyBytes))
	r.Use(HTTPMetrics(deps.Metrics))
	r.GET("/readyz", httpx.Ready(deps.Pool))
	r.GET("/metrics", deps.Metrics.Handler())
	r.Use(TenantGuard(deps.Logger))
	authPerMin, writePerMin, burst := deps.Config.AuthRatePerMin, deps.Config.WriteRatePerMin, deps.Config.RateBurst
	if authPerMin < 1 {
		authPerMin = 10
	}
	if writePerMin < 1 {
		writePerMin = 60
	}
	if burst < 1 {
		burst = 60
	}
	authLimiter := ratelimit.New(authPerMin, burst)
	writeLimiter := ratelimit.New(writePerMin, burst)
	registerRoutes(r, deps, authLimiter, writeLimiter)
	return r
}
