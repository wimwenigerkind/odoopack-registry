package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/bootstrap"
	"github.com/wimwenigerkind/odoopack-registry/internal/buildinfo"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/logger"
	"github.com/wimwenigerkind/odoopack-registry/internal/router"
	"github.com/wimwenigerkind/odoopack-registry/internal/workload"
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
	if err := run(); err != nil {
		bootstrap.Fatal("web stopped", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := logger.Setup(cfg.Log.Level); err != nil {
		return fmt.Errorf("config: %w", err)
	}

	cipher, err := bootstrap.IntegrationCipher(cfg)
	if err != nil {
		return fmt.Errorf("integration encryption: %w", err)
	}

	db, err := database.Open(cfg.Database.DSN)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer func() {
		if err := database.Close(db); err != nil {
			slog.Error("close database", "error", err)
		}
	}()
	if cfg.MigrateOnStart() {
		if err := database.Migrate(context.Background(), db, cipher); err != nil {
			return fmt.Errorf("database migrate: %w", err)
		}
	}

	store, err := bootstrap.Storage(cfg.Storage)
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	authProviders, err := auth.LoadProviders(ctx, cfg.BaseURL, cfg.Auth.Providers)
	if err != nil {
		return fmt.Errorf("auth providers: %w", err)
	}
	authRegistry := auth.NewRegistry(authProviders)

	stateStore, err := bootstrap.StateStore(cfg)
	if err != nil {
		return fmt.Errorf("state store: %w", err)
	}
	defer stateStore.Stop()
	sessionStore, err := bootstrap.SessionStore(cfg)
	if err != nil {
		return fmt.Errorf("session store: %w", err)
	}
	defer sessionStore.Stop()

	for _, name := range cfg.OpenRegistration() {
		slog.Warn("instance is private but auth provider has allow_register true: anybody with an account there can sign up and read every public addon", "provider", name)
	}
	cookieSecure, insecure := config.CookieSecure(cfg.BaseURL, cfg.Auth.CookieSecure)
	if insecure {
		slog.Warn("auth.cookie_secure is false although base_url is https: session cookies are sent over plain http too")
	}
	gin.SetMode(ginMode())
	r, err := router.New(router.Deps{
		DB:               db,
		Cipher:           cipher,
		Storage:          store,
		Auth:             authRegistry,
		States:           stateStore,
		Sessions:         sessionStore,
		Limits:           cfg.Limits,
		Tokens:           cfg.Tokens,
		Mode:             cfg.Instance.Mode,
		BaseURL:          cfg.BaseURL,
		Origins:          cfg.CORS.AllowedOrigins,
		CookieSecure:     cookieSecure,
		WorkloadIdentity: workload.NewVerifier(cfg.WorkloadIdentity.Providers, cfg.BaseURL, nil),
		Log:              slog.Default(),
	})
	if err != nil {
		return fmt.Errorf("router: %w", err)
	}

	addr := cfg.ServerAddress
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

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("starting web server", "addr", addr, "version", buildinfo.Version)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("server: %w", err)
	case <-sigCtx.Done():
	}
	stop()
	slog.Info("web shutting down")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
	}
	return nil
}

// ginMode defaults to release mode, whose recovery output leaves out the
// request dump with its cookies; GIN_MODE still overrides it.
func ginMode() string {
	if m := os.Getenv(gin.EnvGinMode); m != "" {
		return m
	}
	return gin.ReleaseMode
}
