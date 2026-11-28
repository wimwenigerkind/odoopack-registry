package router

import (
	"context"
	"log/slog"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/crypto"
	"github.com/wimwenigerkind/odoopack-registry/internal/git"
	"github.com/wimwenigerkind/odoopack-registry/internal/handler"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/storage"
	"github.com/wimwenigerkind/odoopack-registry/internal/tokenissuer"
	"github.com/wimwenigerkind/odoopack-registry/internal/worker"
	"github.com/wimwenigerkind/odoopack-registry/internal/workload"
	"gorm.io/gorm"
)

// Deps is what the routes take from the outside; repositories and handlers
// are built here from the database.
type Deps struct {
	DB           *gorm.DB
	Cipher       *crypto.Cipher
	Storage      storage.Storage
	Auth         *auth.Registry
	States       auth.StateStore
	Sessions     auth.SessionStore
	Limits       config.Limits
	Tokens       config.Tokens
	Mode         config.Mode
	BaseURL      string
	Origins      []string
	CookieSecure bool
	// WorkloadIdentity is nil when no provider is configured.
	WorkloadIdentity *workload.Verifier
	Log              *slog.Logger
	// Now is time.Now when nil; tests move it to expire device codes.
	Now func() time.Time
}

// New is the engine that production serves and endpoint tests call.
func New(d Deps) (*gin.Engine, error) {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	addonRepo := repository.NewAddonRepository(d.DB)
	repoRepo := repository.NewRepoRepository(d.DB)
	versionRepo := repository.NewAddonVersionRepository(d.DB)
	userRepo := repository.NewUserRepository(d.DB)
	groupRepo := repository.NewGroupRepository(d.DB)
	tokenRepo := repository.NewAPITokenRepository(d.DB)
	serviceAccountRepo := repository.NewServiceAccountRepository(d.DB)
	syncTriggerRepo := repository.NewSyncTriggerRepository(d.DB)
	integrationRepo := repository.NewIntegrationRepository(d.DB, d.Cipher)
	webhookSecretRepo := repository.NewWebhookSecretRepository(d.DB, d.Cipher)
	deviceRepo := repository.NewDeviceAuthorizationRepository(d.DB)
	bindingRepo := repository.NewWorkloadIdentityBindingRepository(d.DB)
	queue := worker.NewQueue(d.DB)
	issuer := tokenissuer.New(tokenRepo, now, d.Tokens.MaxLifetimeDays)
	maxTokenLifetime := tokenissuer.Days(d.Tokens.MaxLifetimeDays)

	addons := handler.NewAddonHandler(addonRepo, repoRepo, versionRepo, groupRepo, userRepo, integrationRepo, d.Storage, d.Mode)
	repos := handler.NewRepoHandler(repoRepo, addonRepo, groupRepo, userRepo, integrationRepo, webhookSecretRepo, d.Mode)
	downloads := handler.NewDownloadHandler(addonRepo, versionRepo, groupRepo, userRepo, d.Storage, d.Mode)
	triggers := handler.NewTriggerHandler(addonRepo, groupRepo, userRepo, syncTriggerRepo, queue, d.Limits.SyncInterval)
	registry := handler.NewRegistryHandler(addonRepo, repository.NewBuildRepository(d.DB), groupRepo, userRepo, integrationRepo, d.Auth, d.Storage, d.Mode, d.BaseURL, git.SizeLimits{Clone: d.Limits.CloneMaxSize, Zip: d.Limits.ZipMaxSize})
	authH := handler.NewAuthHandler(d.Auth, d.States, d.Sessions, userRepo, groupRepo, integrationRepo, d.CookieSecure)
	groups := handler.NewGroupHandler(groupRepo, userRepo, addonRepo)
	users := handler.NewUserHandler(userRepo, groupRepo, d.Sessions)
	tokens := handler.NewTokenHandler(tokenRepo, issuer)
	serviceAccounts := handler.NewServiceAccountHandler(serviceAccountRepo, groupRepo, tokenRepo, issuer)
	integrations := handler.NewIntegrationHandler(d.Auth, d.States, integrationRepo, d.CookieSecure)
	webhooks := handler.NewWebhookHandler(repoRepo, webhookSecretRepo, addonRepo, queue, d.BaseURL, now)
	devices := handler.NewDeviceHandler(deviceRepo, issuer, d.BaseURL, now)
	workloads := handler.NewWorkloadIdentityHandler(serviceAccountRepo, bindingRepo, tokenRepo, issuer, d.WorkloadIdentity, now)

	problem.UseJSONFieldNames()
	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.NoRoute(problem.NoRoute)
	r.NoMethod(problem.NoMethod)
	r.Use(middleware.RequestID(), middleware.RequestLogger(d.Log), problem.Recovery(d.Log))
	if len(d.Origins) > 0 {
		r.Use(cors.New(cors.Config{
			AllowOrigins:     d.Origins,
			AllowMethods:     []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
			AllowHeaders:     []string{"Authorization", "Content-Type"},
			AllowCredentials: true,
			MaxAge:           12 * time.Hour,
		}))
	}
	if err := r.SetTrustedProxies(nil); err != nil {
		return nil, err
	}

	requireAuth := middleware.RequireAuth(d.Sessions, userRepo)
	requireAdmin := middleware.RequireAdmin(d.Sessions, userRepo)
	optionalAuth := middleware.OptionalAuth(d.Sessions, userRepo)
	registryAuth := middleware.RegistryAuth(tokenRepo, maxTokenLifetime, d.Mode, d.BaseURL, now)
	// The webhook also takes a signature instead, which the handler checks.
	webhookAuth := middleware.OptionalToken(tokenRepo, maxTokenLifetime, d.BaseURL, apitoken.ScopeAddonsSync, now)
	sameOrigin := middleware.SameOrigin(append([]string{d.BaseURL}, d.Origins...))

	api := r.Group("/api/v1", sameOrigin, problem.Handler(d.Log))
	{
		api.GET("/me", requireAuth, authH.Me)
		api.GET("/addons", optionalAuth, addons.List)
		api.GET("/series", optionalAuth, addons.ListSeries)
		api.POST("/addons", requireAuth, addons.Register)
		api.GET("/addons/:id", optionalAuth, addons.Get)
		api.PATCH("/addons/:id", requireAuth, addons.Update)
		api.DELETE("/addons/:id", requireAuth, addons.Delete)
		api.GET("/addons/:id/versions/:version/download", optionalAuth, downloads.Zipball)
		api.GET("/addons/:id/versions/:version/readme", optionalAuth, addons.Readme)
		api.DELETE("/addons/:id/versions/:version", requireAuth, addons.DeleteVersion)
		api.POST("/addons/:id/sync", requireAuth, triggers.Sync)

		api.GET("/repos/:id", optionalAuth, repos.Get)
		api.PATCH("/repos/:id", requireAuth, repos.Update)
		api.DELETE("/repos/:id", requireAuth, repos.Delete)
		api.POST("/repos/:id/webhook-secret", requireAuth, repos.RotateWebhookSecret)
		api.DELETE("/repos/:id/webhook-secret", requireAuth, repos.DeleteWebhookSecret)
		api.GET("/me/repos", requireAuth, repos.ListMine)

		api.POST("/me/tokens", requireAuth, tokens.Create)
		api.GET("/me/tokens", requireAuth, tokens.List)
		api.DELETE("/me/tokens/:id", requireAuth, tokens.Delete)

		api.GET("/me/integrations", requireAuth, integrations.List)
		api.DELETE("/me/integrations/:id", requireAuth, integrations.Delete)
		api.DELETE("/me/identities/:id", requireAuth, authH.UnlinkIdentity)

		api.GET("/device/:user_code", requireAuth, devices.Get)
		api.POST("/device/:user_code", requireAuth, devices.Decide)
	}

	if d.Mode == config.ModePrivate {
		api.GET("/users", requireAdmin, users.List)
		api.PATCH("/users/:id", requireAdmin, users.Update)
		api.POST("/users/:id/disable", requireAdmin, users.Disable)
		api.POST("/users/:id/enable", requireAdmin, users.Enable)

		api.POST("/groups", requireAdmin, groups.Create)
		api.GET("/groups", requireAdmin, groups.List)
		api.GET("/groups/:id", requireAdmin, groups.Get)
		api.DELETE("/groups/:id", requireAdmin, groups.Delete)
		api.POST("/groups/:id/members", requireAdmin, groups.AddMember)
		api.DELETE("/groups/:id/members/:user_id", requireAdmin, groups.RemoveMember)
		api.GET("/groups/:id/members", requireAdmin, groups.ListMembers)
		api.POST("/groups/:id/addons", requireAdmin, groups.GrantAddon)
		api.DELETE("/groups/:id/addons/:addon_id", requireAdmin, groups.RevokeAddon)
		api.GET("/groups/:id/addons", requireAdmin, groups.ListAddons)
		api.GET("/groups/:id/service-accounts", requireAdmin, serviceAccounts.ListOfGroup)
		api.POST("/groups/:id/service-accounts", requireAdmin, serviceAccounts.AddToGroup)
		api.DELETE("/groups/:id/service-accounts/:service_account_id", requireAdmin, serviceAccounts.RemoveFromGroup)
		api.POST("/service-accounts", requireAdmin, serviceAccounts.Create)
		api.GET("/service-accounts", requireAdmin, serviceAccounts.ListAll)
		api.GET("/service-accounts/:id", requireAdmin, serviceAccounts.Get)
		api.DELETE("/service-accounts/:id", requireAdmin, serviceAccounts.Delete)
		api.POST("/service-accounts/:id/suspend", requireAdmin, serviceAccounts.Suspend)
		api.POST("/service-accounts/:id/resume", requireAdmin, serviceAccounts.Resume)
		api.POST("/service-accounts/:id/tokens", requireAdmin, serviceAccounts.CreateToken)
		api.GET("/service-accounts/:id/tokens", requireAdmin, serviceAccounts.ListTokens)
		api.DELETE("/service-accounts/:id/tokens/:token_id", requireAdmin, serviceAccounts.DeleteToken)
		api.GET("/service-accounts/:id/workload-identity-bindings", requireAdmin, workloads.ListBindings)
		api.POST("/service-accounts/:id/workload-identity-bindings", requireAdmin, workloads.CreateBinding)
		api.DELETE("/service-accounts/:id/workload-identity-bindings/:binding_id", requireAdmin, workloads.DeleteBinding)
		api.GET("/workload-identity/providers", requireAdmin, workloads.ListProviders)
	}

	reg := r.Group("/registry/v1", problem.Handler(d.Log))
	{
		reg.GET("/addons/*name", registryAuth, registry.Get)
		reg.GET("/zipball/:addon_id/:reference", registryAuth, registry.Zipball)
	}

	// The CLI and CI jobs have no session and send no Origin; they prove
	// themselves with the device code or the CI token alone.
	oauth := r.Group("/oauth", problem.Handler(d.Log))
	{
		oauth.POST("/device/code", devices.Code)
		oauth.POST("/token", handler.OAuthToken(devices, workloads))
	}

	r.GET("/auth/providers", authH.ListProviders)
	a := r.Group("/auth/:provider", problem.RedirectHandler(d.Log, "/login"))
	{
		a.GET("/login", authH.Login)
		// The handlers check the session themselves, so that a missing one
		// redirects instead of answering with a problem body.
		a.GET("/link", optionalAuth, authH.Link)
		a.GET("/callback", authH.Callback)
	}
	r.POST("/auth/logout", sameOrigin, requireAuth, authH.Logout)

	r.GET("/integrations/providers", requireAuth, integrations.ListProviders)
	r.GET("/integrations/:provider/connect", problem.RedirectHandler(d.Log, "/profile"), optionalAuth, integrations.Connect)

	r.POST("/webhooks/forgejo", problem.Handler(d.Log), webhookAuth, webhooks.Forgejo)

	registerHealth(r, func(ctx context.Context) error {
		sqlDB, err := d.DB.DB()
		if err != nil {
			return err
		}
		return sqlDB.PingContext(ctx)
	})
	return r, nil
}

// registerHealth leaves Redis out of readiness on purpose: it only holds
// sessions and login states, and a Redis outage must not take every pod out
// of the service and stop CLI installs, which need the database and storage.
func registerHealth(r *gin.Engine, pingDB func(context.Context) error) {
	h := handler.NewHealthHandler(handler.HealthCheck{Name: "database", Fn: pingDB})
	r.GET("/healthz", h.Live)
	r.GET("/readyz", h.Ready)
}
