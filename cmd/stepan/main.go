package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/jackc/pgx/v5/pgxpool"

	"stepan/internal/classifier"
	"stepan/internal/config"
	"stepan/internal/health"
	"stepan/internal/service"
	postgresstore "stepan/internal/storage/postgres"
	telegramapp "stepan/internal/telegram"
)

var (
	version   = "dev"
	commit    = "unknown"
	buildDate = "unknown"
)

func main() {
	if len(os.Args) > 1 {
		if os.Args[1] != "healthcheck" || len(os.Args) > 3 {
			bootstrapLogger().Error("unknown command", "command", os.Args[1])
			os.Exit(2)
		}
		url := "http://127.0.0.1:8080/readyz"
		if len(os.Args) == 3 {
			url = os.Args[2]
		}
		if err := checkHealth(context.Background(), url); err != nil {
			bootstrapLogger().Error("healthcheck failed", "error", err)
			os.Exit(1)
		}
		return
	}

	cfg, err := config.Load()
	if err != nil {
		bootstrapLogger().Error("configuration failed", "error", err)
		os.Exit(1)
	}

	logger := newLogger(cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, cfg, logger); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("application stopped with error", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("parse database configuration: %w", err)
	}
	poolCfg.MaxConns = int32(cfg.DatabaseMaxConns)
	poolCfg.MinConns = int32(cfg.DatabaseMinConns)
	poolCfg.MaxConnLifetime = time.Hour
	poolCfg.MaxConnIdleTime = 30 * time.Minute
	poolCfg.HealthCheckPeriod = time.Minute
	if _, ok := poolCfg.ConnConfig.RuntimeParams["application_name"]; !ok {
		poolCfg.ConnConfig.RuntimeParams["application_name"] = "stepan"
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()

	startupCtx, cancel := context.WithTimeout(ctx, cfg.StartupTimeout)
	defer cancel()
	if err := waitForDatabase(startupCtx, pool, logger); err != nil {
		return err
	}
	if err := postgresstore.Migrate(startupCtx, pool, logger); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	repo := postgresstore.New(pool, cfg.QueryTimeout)
	svc := service.New(repo, classifier.NewRussianVacation(), cfg.MaxItemLength)
	handler := telegramapp.NewHandler(svc, logger)

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = max(20, cfg.TelegramWorkers*4)
	transport.MaxIdleConnsPerHost = max(10, cfg.TelegramWorkers*2)
	transport.IdleConnTimeout = 90 * time.Second
	defer transport.CloseIdleConnections()
	telegramClient := &http.Client{Transport: transport, Timeout: 65 * time.Second}

	telegramBot, err := bot.New(cfg.BotToken,
		bot.WithSkipGetMe(),
		bot.WithHTTPClient(50*time.Second, telegramClient),
		bot.WithAllowedUpdates(bot.AllowedUpdates{
			models.AllowedUpdateMessage,
			models.AllowedUpdateCallbackQuery,
		}),
		bot.WithWorkers(cfg.TelegramWorkers),
		bot.WithErrorsHandler(func(err error) {
			logger.Error("telegram polling error", "error", err)
		}),
		bot.WithDefaultHandler(handler.Handle),
		bot.WithMiddlewares(telegramapp.ObservabilityMiddleware(logger)),
	)
	if err != nil {
		return fmt.Errorf("create telegram bot: %w", err)
	}

	me, err := telegramBot.GetMe(startupCtx)
	if err != nil {
		return fmt.Errorf("get bot identity: %w", err)
	}
	handler.SetBotUsername(me.Username)

	runCtx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	healthServer := &http.Server{
		Addr:              cfg.HealthAddr,
		Handler:           health.NewHandler(pool, min(cfg.QueryTimeout, 2*time.Second)),
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    8 << 10,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	go func() {
		if err := healthServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			stop(fmt.Errorf("serve health endpoint: %w", err))
		}
	}()

	logger.Info("bot started",
		"bot_username", me.Username,
		"workers", cfg.TelegramWorkers,
		"health_addr", cfg.HealthAddr,
		"version", version,
		"commit", commit,
		"build_date", buildDate,
	)
	telegramBot.Start(runCtx)
	logger.Info("bot stopped")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer shutdownCancel()
	shutdownErr := healthServer.Shutdown(shutdownCtx)
	cause := context.Cause(runCtx)
	if errors.Is(cause, context.Canceled) {
		cause = nil
	}
	if shutdownErr != nil {
		shutdownErr = fmt.Errorf("shut down health endpoint: %w", shutdownErr)
	}
	return errors.Join(cause, shutdownErr)
}

type databasePinger interface {
	Ping(context.Context) error
}

func waitForDatabase(ctx context.Context, database databasePinger, logger *slog.Logger) error {
	const maxBackoff = 3 * time.Second
	backoff := 250 * time.Millisecond
	for attempt := 1; ; attempt++ {
		err := database.Ping(ctx)
		if err == nil {
			if attempt > 1 {
				logger.Info("database became ready", "attempt", attempt)
			}
			return nil
		}
		if ctx.Err() != nil {
			return fmt.Errorf("wait for database readiness: %w", errors.Join(ctx.Err(), err))
		}
		logger.Warn("database is not ready", "attempt", attempt, "retry_in", backoff, "error", err)
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("wait for database readiness: %w", errors.Join(ctx.Err(), err))
		case <-timer.C:
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

func checkHealth(ctx context.Context, url string) error {
	return checkHealthWithClient(ctx, http.DefaultClient, url)
}

type httpDoer interface {
	Do(*http.Request) (*http.Response, error)
}

func checkHealthWithClient(ctx context.Context, client httpDoer, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("request readiness endpoint: %w", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<10))
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("readiness endpoint returned %s", response.Status)
	}
	return nil
}

func bootstrapLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, nil))
}

func newLogger(level, format string) *slog.Logger {
	var parsedLevel slog.Level
	if err := parsedLevel.UnmarshalText([]byte(level)); err != nil {
		parsedLevel = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: parsedLevel}
	if format == "text" {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}
