package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/bootstrap"
	"github.com/wimwenigerkind/odoopack-registry/internal/buildinfo"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/git"
	"github.com/wimwenigerkind/odoopack-registry/internal/handler"
	"github.com/wimwenigerkind/odoopack-registry/internal/logger"
	"github.com/wimwenigerkind/odoopack-registry/internal/middleware"
	"github.com/wimwenigerkind/odoopack-registry/internal/problem"
	"github.com/wimwenigerkind/odoopack-registry/internal/repository"
	"github.com/wimwenigerkind/odoopack-registry/internal/worker"
)

// The write timeout runs from the end of the request headers to the end of the
// response, so it has to cover an on-demand rebuild of a zipball (up to two
// minutes, see RegistryHandler.Zipball) plus streaming the archive.
const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 5 * time.Minute
	idleTimeout       = 2 * time.Minute
)

func main() {
	config.LoadConfig()
	logger.Setup(viper.GetString("log.level"))

	mode := viper.GetString("instance.mode")
	if err := config.ValidateInstanceMode(mode); err != nil {
		bootstrap.Fatal("config", err)
	}
	limits, err := config.LoadLimits()
	if err != nil {
		bootstrap.Fatal("config", err)
	}

	cipher, err := bootstrap.IntegrationCipher()
	if err != nil {
		bootstrap.Fatal("integration encryption", err)
	}

	db, err := database.Connect(viper.GetString("database.dsn"))
	if err != nil {
		bootstrap.Fatal("database connect", err)
	}
	if config.AutoMigrate() {
		if err := database.Migrate(db, cipher); err != nil {
			bootstrap.Fatal("database migrate", err)
		}
	}

	store, err := bootstrap.Storage()
	if err != nil {
		bootstrap.Fatal("storage", err)
	}

	addonRepo := repository.NewAddonRepository(db)
	repoRepo := repository.NewRepoRepository(db)
	versionRepo := repository.NewAddonVersionRepository(db)
	userRepo := repository.NewUserRepository(db)
	groupRepo := repository.NewGroupRepository(db)
	tokenRepo := repository.NewApiTokenRepository(db)
	syncTriggerRepo := repository.NewSyncTriggerRepository(db)
	integrationRepo := repository.NewIntegrationRepository(db, cipher)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	authProviders, err := auth.LoadProviders(ctx, viper.GetString("base_url"))
	if err != nil {
		bootstrap.Fatal("auth providers", err)
	}
	authRegistry := auth.NewRegistry(authProviders)

	queue := worker.NewQueue(db)

	stateStore, err := bootstrap.StateStore()
	if err != nil {
		bootstrap.Fatal("state store", err)
	}
	defer stateStore.Stop()
	sessionStore, err := bootstrap.SessionStore()
	if err != nil {
		bootstrap.Fatal("session store", err)
	}
	defer sessionStore.Stop()

	baseURL := strings.TrimSpace(viper.GetString("base_url"))
	if baseURL == "" {
		bootstrap.Fatal("config", fmt.Errorf("base_url must be set"))
	}
	addonHandler := handler.NewAddonHandler(addonRepo, repoRepo, versionRepo, groupRepo, userRepo, integrationRepo, store, mode)
	repoHandler := handler.NewRepoHandler(repoRepo, addonRepo, groupRepo, userRepo, integrationRepo, mode)
	downloadHandler := handler.NewDownloadHandler(addonRepo, versionRepo, groupRepo, userRepo, store, mode)
	triggerHandler := handler.NewTriggerHandler(addonRepo, groupRepo, userRepo, syncTriggerRepo, queue, limits.SyncInterval)
	registryHandler := handler.NewRegistryHandler(addonRepo, groupRepo, userRepo, integrationRepo, authRegistry, store, mode, baseURL, git.SizeLimits{Clone: limits.CloneMaxSize, Zip: limits.ZipMaxSize})
	var explicitSecure *bool
	if viper.IsSet("auth.cookie_secure") {
		v := viper.GetBool("auth.cookie_secure")
		explicitSecure = &v
	}
	cookieSecure, insecure := config.CookieSecure(baseURL, explicitSecure)
	if insecure {
		slog.Warn("auth.cookie_secure is false although base_url is https: session cookies are sent over plain http too")
	}
	authHandler := handler.NewAuthHandler(authRegistry, stateStore, sessionStore, userRepo, groupRepo, integrationRepo, cookieSecure)
	groupHandler := handler.NewGroupHandler(groupRepo, userRepo, addonRepo)
	userHandler := handler.NewUserHandler(userRepo, groupRepo)
	tokenHandler := handler.NewTokenHandler(tokenRepo)
	integrationHandler := handler.NewIntegrationHandler(authRegistry, stateStore, integrationRepo, cookieSecure)
	webhookHandler := handler.NewWebhookHandler(addonRepo, queue)

	gin.SetMode(ginMode())
	problem.UseJSONFieldNames()
	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.NoRoute(problem.NoRoute)
	r.NoMethod(problem.NoMethod)
	r.Use(middleware.RequestID(), middleware.RequestLogger(slog.Default()), problem.Recovery(slog.Default()))

	origins := viper.GetStringSlice("cors.allowed_origins")
	if len(origins) > 0 {
		r.Use(cors.New(cors.Config{
			AllowOrigins:     origins,
			AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			AllowHeaders:     []string{"Authorization", "Content-Type"},
			AllowCredentials: true,
			MaxAge:           12 * time.Hour,
		}))
	}

	if err := r.SetTrustedProxies(nil); err != nil {
		bootstrap.Fatal("trusted proxies", err)
	}
	requireAuth := middleware.RequireAuth(sessionStore)
	requireAdmin := middleware.RequireAdmin(sessionStore, userRepo)
	optionalAuth := middleware.OptionalAuth(sessionStore)
	registryAuth := middleware.RegistryAuth(tokenRepo, mode, baseURL)
	webhookAuth := middleware.RequireToken(tokenRepo, baseURL, apitoken.ScopeAddonsSync)
	sameOrigin := middleware.SameOrigin(append([]string{baseURL}, origins...))
	registerRoutes(r, mode, addonHandler, repoHandler, downloadHandler, triggerHandler, registryHandler, authHandler, groupHandler, userHandler, tokenHandler, integrationHandler, webhookHandler, requireAuth, requireAdmin, optionalAuth, registryAuth, webhookAuth, sameOrigin)

	registerHealth(r, func(ctx context.Context) error {
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		return sqlDB.PingContext(ctx)
	})

	addr := viper.GetString("server_address")
	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		slog.Info("starting web server", "addr", addr, "version", buildinfo.Version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			bootstrap.Fatal("server", err)
		}
	}()

	<-sigCtx.Done()
	stop()
	slog.Info("web shutting down")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
	}
}

func registerRoutes(r *gin.Engine, mode string, addons *handler.AddonHandler, repos *handler.RepoHandler, downloads *handler.DownloadHandler, triggers *handler.TriggerHandler, registry *handler.RegistryHandler, authH *handler.AuthHandler, groups *handler.GroupHandler, users *handler.UserHandler, tokens *handler.TokenHandler, integrations *handler.IntegrationHandler, webhooks *handler.WebhookHandler, requireAuth, requireAdmin, optionalAuth, registryAuth, webhookAuth, sameOrigin gin.HandlerFunc) {
	api := r.Group("/api/v1", sameOrigin, problem.LegacyHandler(slog.Default()))
	{
		api.GET("/me", requireAuth, authH.Me)
		api.GET("/addons", optionalAuth, addons.List)
		api.GET("/series", optionalAuth, addons.ListSeries)
		api.POST("/addons", requireAuth, addons.Register)
		api.GET("/addons/:id", optionalAuth, addons.Get)
		api.PUT("/addons/:id", requireAuth, addons.Update)
		api.DELETE("/addons/:id", requireAuth, addons.Delete)
		api.GET("/addons/:id/versions/:version/download", optionalAuth, downloads.Zipball)
		api.GET("/addons/:id/versions/:version/readme", optionalAuth, addons.Readme)
		api.DELETE("/addons/:id/versions/:version", requireAuth, addons.DeleteVersion)
		api.POST("/addons/:id/sync", requireAuth, triggers.Sync)

		api.GET("/repos/:id", optionalAuth, repos.Get)
		api.PUT("/repos/:id", requireAuth, repos.Update)
		api.DELETE("/repos/:id", requireAuth, repos.Delete)
		api.GET("/me/repos", requireAuth, repos.ListMine)

		api.POST("/me/tokens", requireAuth, tokens.Create)
		api.GET("/me/tokens", requireAuth, tokens.List)
		api.DELETE("/me/tokens/:id", requireAuth, tokens.Delete)

		api.GET("/me/integrations", requireAuth, integrations.List)
		api.DELETE("/me/integrations/:id", requireAuth, integrations.Delete)
		api.DELETE("/me/identities/:id", requireAuth, authH.UnlinkIdentity)
	}

	if mode == "private" {
		api.GET("/users", requireAdmin, users.List)
		api.PATCH("/users/:id", requireAdmin, users.Update)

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
	}

	reg := r.Group("/registry/v1", problem.Handler(slog.Default()))
	{
		reg.GET("/addons/*name", registryAuth, registry.Get)
		reg.GET("/zipball/:addon_id/:reference", registryAuth, registry.Zipball)
	}

	r.GET("/auth/providers", authH.ListProviders)
	a := r.Group("/auth/:provider", problem.Handler(slog.Default()))
	{
		a.GET("/login", authH.Login)
		a.GET("/link", requireAuth, authH.Link)
		a.GET("/callback", authH.Callback)
	}
	r.POST("/auth/logout", sameOrigin, requireAuth, authH.Logout)

	r.GET("/integrations/providers", requireAuth, integrations.ListProviders)
	r.GET("/integrations/:provider/connect", problem.Handler(slog.Default()), requireAuth, integrations.Connect)

	r.POST("/webhooks/forgejo", problem.Handler(slog.Default()), webhookAuth, webhooks.Forgejo)
}

// registerHealth leaves Redis out of readiness on purpose: it only holds
// sessions and login states, and a Redis outage must not take every pod out
// of the service and stop CLI installs, which need the database and storage.
func registerHealth(r *gin.Engine, pingDB func(context.Context) error) {
	h := handler.NewHealthHandler(handler.HealthCheck{Name: "database", Fn: pingDB})
	r.GET("/healthz", h.Live)
	r.GET("/readyz", h.Ready)
}

// ginMode defaults to release mode, whose recovery output leaves out the
// request dump with its cookies; GIN_MODE still overrides it.
func ginMode() string {
	if m := os.Getenv(gin.EnvGinMode); m != "" {
		return m
	}
	return gin.ReleaseMode
}
