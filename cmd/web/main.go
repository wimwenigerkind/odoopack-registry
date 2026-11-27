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

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"github.com/wimwenigerkind/odoopack-registry/internal/auth"
	"github.com/wimwenigerkind/odoopack-registry/internal/bootstrap"
	"github.com/wimwenigerkind/odoopack-registry/internal/buildinfo"
	"github.com/wimwenigerkind/odoopack-registry/internal/config"
	"github.com/wimwenigerkind/odoopack-registry/internal/database"
	"github.com/wimwenigerkind/odoopack-registry/internal/logger"
	"github.com/wimwenigerkind/odoopack-registry/internal/router"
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
	config.LoadConfig()
	if err := logger.Setup(viper.GetString("log.level")); err != nil {
		return fmt.Errorf("config: %w", err)
	}

	mode := viper.GetString("instance.mode")
	if err := config.ValidateInstanceMode(mode); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	limits, err := config.LoadLimits()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	cipher, err := bootstrap.IntegrationCipher()
	if err != nil {
		return fmt.Errorf("integration encryption: %w", err)
	}

	db, err := database.Connect(viper.GetString("database.dsn"))
	if err != nil {
		return fmt.Errorf("database connect: %w", err)
	}
	if config.AutoMigrate() {
		if err := database.Migrate(db, cipher); err != nil {
			return fmt.Errorf("database migrate: %w", err)
		}
	}

	store, err := bootstrap.Storage()
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	authProviders, err := auth.LoadProviders(ctx, viper.GetString("base_url"))
	if err != nil {
		return fmt.Errorf("auth providers: %w", err)
	}
	authRegistry := auth.NewRegistry(authProviders)

	stateStore, err := bootstrap.StateStore()
	if err != nil {
		return fmt.Errorf("state store: %w", err)
	}
	defer stateStore.Stop()
	sessionStore, err := bootstrap.SessionStore()
	if err != nil {
		return fmt.Errorf("session store: %w", err)
	}
	defer sessionStore.Stop()

	baseURL := strings.TrimSpace(viper.GetString("base_url"))
	if baseURL == "" {
		return errors.New("config: base_url must be set")
	}
	var explicitSecure *bool
	if viper.IsSet("auth.cookie_secure") {
		v := viper.GetBool("auth.cookie_secure")
		explicitSecure = &v
	}
	cookieSecure, insecure := config.CookieSecure(baseURL, explicitSecure)
	if insecure {
		slog.Warn("auth.cookie_secure is false although base_url is https: session cookies are sent over plain http too")
	}
	gin.SetMode(ginMode())
	r, err := router.New(router.Deps{
		DB:           db,
		Cipher:       cipher,
		Storage:      store,
		Auth:         authRegistry,
		States:       stateStore,
		Sessions:     sessionStore,
		Limits:       limits,
		Mode:         mode,
		BaseURL:      baseURL,
		Origins:      viper.GetStringSlice("cors.allowed_origins"),
		CookieSecure: cookieSecure,
		Log:          slog.Default(),
	})
	if err != nil {
		return fmt.Errorf("router: %w", err)
	}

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
