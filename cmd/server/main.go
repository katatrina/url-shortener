package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/katatrina/url-shortener/internal/auth"
	"github.com/katatrina/url-shortener/internal/click"
	"github.com/katatrina/url-shortener/internal/config"
	"github.com/katatrina/url-shortener/internal/link"
	"github.com/katatrina/url-shortener/internal/logger"
	"github.com/katatrina/url-shortener/internal/ratelimit"
	"github.com/katatrina/url-shortener/internal/router"
	"github.com/katatrina/url-shortener/internal/safebrowsing"
	"github.com/katatrina/url-shortener/internal/session"
	"github.com/katatrina/url-shortener/internal/turnstile"
	"github.com/katatrina/url-shortener/internal/user"
)

const (
	clickBufferSize    = 1024
	clickBatchSize     = 100
	clickFlushInterval = 5 * time.Second

	geoipDBPath = "geoip/dbip-country-lite.mmdb"
)

func main() {
	if err := run(); err != nil {
		slog.Error("application error", slog.Any("error", err))
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger.Setup(cfg.LogLevel, cfg.Env.IsProd())
	cfg.Log()

	db, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("create db pool: %w", err)
	}
	defer func() {
		slog.Info("closing db pool...")
		db.Close()
		slog.Info("db pool closed")
	}()

	if err := db.Ping(context.Background()); err != nil {
		return fmt.Errorf("ping db: %w", err)
	}
	slog.Info("connected to db")

	countryResolver := click.CountryResolver(click.NoopResolver{})
	if geo, err := click.NewMMDBResolver(geoipDBPath); err != nil {
		slog.Warn("geoip disabled: cannot open database",
			slog.String("path", geoipDBPath),
			slog.Any("error", err),
		)
	} else {
		countryResolver = geo
		defer func() {
			if err := geo.Close(); err != nil {
				slog.Warn("closing geoip database failed", slog.Any("error", err))
			}
		}()
		slog.Info("geoip enabled", slog.String("path", geoipDBPath))
	}

	clickPipeline := click.NewPipeline(click.NewWriter(db), countryResolver,
		clickBufferSize, clickBatchSize, clickFlushInterval)

	pipelineCtx, stopPipeline := context.WithCancel(context.Background())
	defer stopPipeline()
	pipelineDone := make(chan struct{})
	go func() {
		clickPipeline.Run(pipelineCtx)
		close(pipelineDone)
	}()

	limits := ratelimit.NewSet()
	cleanupCtx, stopCleanup := context.WithCancel(context.Background())
	defer stopCleanup()
	go limits.RunCleanup(cleanupCtx, time.Minute)

	sessionSvc := session.NewService(session.NewRepository(db), cfg.SessionTTL)
	userSvc := user.NewService(user.NewRepository(db))
	// Hostname is only checked in prod; Cloudflare's test keys report a placeholder host.
	var captchaHost string
	if cfg.Env.IsProd() {
		appURL, err := url.Parse(cfg.AppURL)
		if err != nil {
			return fmt.Errorf("parse APP_URL: %w", err)
		}
		captchaHost = appURL.Hostname()
	}
	captchaVerifier := turnstile.NewClient(cfg.TurnstileSecretKey, captchaHost)
	loginGuard := auth.NewLoginGuard(limits.LoginFailIP, limits.LoginFailEmail, captchaVerifier)
	authHandler := auth.NewHandler(auth.NewService(userSvc, sessionSvc), limits.LoginEmail, loginGuard, captchaVerifier)
	userHandler := user.NewHandler(userSvc)
	var threatLookup link.ThreatLookup
	if cfg.SafeBrowsingAPIKey != "" {
		threatLookup = safebrowsing.NewClient(cfg.SafeBrowsingAPIKey)
	}
	linkSvc := link.NewService(link.NewRepository(db), cfg.MaxLinksPerUser, threatLookup, []string{cfg.RedirectHost})
	linkHandler := link.NewHandler(linkSvc, cfg.ShortURLBase, clickPipeline, cfg.AppURL)

	r := router.New(cfg, authHandler, userHandler, linkHandler, sessionSvc, limits)

	srv := &http.Server{
		Addr:    ":8080",
		Handler: r,

		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErr := make(chan error)
	go func() {
		slog.Info("server starting", slog.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	notifyCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErr:
		return fmt.Errorf("start server: %w", err)
	case <-notifyCtx.Done():
		stop()
		slog.Info("shutting down server gracefully...")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("graceful shutdown failed", slog.Any("error", err))
	} else {
		slog.Info("server stopped")
	}

	slog.Info("draining click pipeline...")
	stopPipeline()
	<-pipelineDone
	slog.Info("click pipeline drained")

	return nil
}
