package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/katatrina/url-shortener/internal/auth"
	"github.com/katatrina/url-shortener/internal/click"
	"github.com/katatrina/url-shortener/internal/config"
	"github.com/katatrina/url-shortener/internal/googleauth"
	"github.com/katatrina/url-shortener/internal/link"
	"github.com/katatrina/url-shortener/internal/logger"
	"github.com/katatrina/url-shortener/internal/mail"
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

	countryDBPath = "dbip-country-lite.mmdb"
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
	if mmdbResolver, err := click.NewMMDBResolver(countryDBPath); err != nil {
		slog.Warn("country resolver disabled: cannot open database",
			slog.String("path", countryDBPath),
			slog.Any("error", err),
		)
	} else {
		countryResolver = mmdbResolver
		defer func() {
			if err := mmdbResolver.Close(); err != nil {
				slog.Warn("closing country database failed", slog.Any("error", err))
			}
		}()
		slog.Info("country resolver enabled", slog.String("path", countryDBPath))
	}

	clickPipeline := click.NewPipeline(click.NewWriter(db), countryResolver,
		clickBufferSize, clickBatchSize, clickFlushInterval)

	clickPipelineCtx, stopClickPipeline := context.WithCancel(context.Background())
	defer stopClickPipeline()
	clickPipelineDone := make(chan struct{})
	go func() {
		clickPipeline.Run(clickPipelineCtx)
		close(clickPipelineDone)
	}()

	rateLimits := ratelimit.NewSet()
	cleanupCtx, stopCleanup := context.WithCancel(context.Background())
	defer stopCleanup()
	go rateLimits.RunCleanup(cleanupCtx, time.Minute)

	sessionSvc := session.NewService(session.NewRepository(db), cfg.SessionTTL)
	userSvc := user.NewService(user.NewRepository(db))
	var turnstileExpectedHostname string
	if cfg.Env.IsProd() {
		turnstileExpectedHostname = cfg.FrontendHostname()
	}
	turnstileClient := turnstile.NewClient(cfg.TurnstileSecretKey, turnstileExpectedHostname)
	var mailer auth.Mailer = mail.NewLogSender()
	if cfg.MailProvider == config.MailProviderResend {
		mailer = mail.NewResendSender(cfg.MailAPIKey, cfg.MailFrom)
	}
	authSvc := auth.NewService(userSvc, sessionSvc, auth.NewOTPCodeRepository(db), mailer)
	loginGuard := auth.NewLoginGuard(rateLimits.LoginFailurePerIP, rateLimits.LoginFailurePerEmail, turnstileClient)
	authHandler := auth.NewHandler(
		authSvc,
		rateLimits.LoginPerEmail,
		rateLimits.SignupMailPerEmailMinute,
		rateLimits.SignupMailPerEmailDay,
		rateLimits.SignupMailPerIPDay,
		loginGuard,
		turnstileClient,
		rateLimits.GoogleLoginPerIP,
		googleauth.NewClient(cfg.GoogleClientID, cfg.GoogleClientSecret, cfg.GoogleRedirectURL),
		cfg.FrontendURL,
	)
	userHandler := user.NewHandler(userSvc)
	linkSvc := link.NewService(link.NewRepository(db), cfg.MaxLinksPerUser, safebrowsing.NewClient(cfg.SafeBrowsingAPIKey), []string{cfg.RedirectHost})
	linkHandler := link.NewHandler(linkSvc, cfg.ShortURLBase, clickPipeline, cfg.FrontendURL)

	r := router.New(cfg, authHandler, userHandler, linkHandler, sessionSvc, rateLimits)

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

	signalCtx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	select {
	case err := <-serverErr:
		return fmt.Errorf("start server: %w", err)
	case <-signalCtx.Done():
		stopSignals()
		slog.Info("shutting down server gracefully...")
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("graceful shutdown failed", slog.Any("error", err))
	} else {
		slog.Info("server stopped")
	}

	slog.Info("draining click pipeline...")
	stopClickPipeline()
	<-clickPipelineDone
	slog.Info("click pipeline drained")

	return nil
}
