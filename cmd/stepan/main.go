package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/jackc/pgx/v5/pgxpool"

	"stepan/internal/classifier"
	"stepan/internal/config"
	"stepan/internal/service"
	postgresstore "stepan/internal/storage/postgres"
	telegramapp "stepan/internal/telegram"
)

func main() {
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
		return errors.New("parse database configuration: " + err.Error())
	}
	poolCfg.MaxConns = cfg.DatabaseMaxConns
	poolCfg.MinConns = cfg.DatabaseMinConns
	poolCfg.MaxConnLifetime = time.Hour

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return errors.New("create database pool: " + err.Error())
	}
	defer pool.Close()

	startupCtx, cancel := context.WithTimeout(ctx, cfg.StartupTimeout)
	defer cancel()
	if err := pool.Ping(startupCtx); err != nil {
		return errors.New("connect to database: " + err.Error())
	}
	if err := postgresstore.Migrate(startupCtx, pool, logger); err != nil {
		return errors.New("run migrations: " + err.Error())
	}

	repo := postgresstore.New(pool, cfg.QueryTimeout)
	svc := service.New(repo, classifier.NewRussianVacation(), cfg.MaxItemLength)
	handler := telegramapp.NewHandler(svc, logger)

	var telegramBot *bot.Bot
	telegramBot, err = bot.New(cfg.BotToken,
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
		return errors.New("create telegram bot: " + err.Error())
	}

	me, err := telegramBot.GetMe(startupCtx)
	if err != nil {
		return errors.New("get bot identity: " + err.Error())
	}
	handler.SetBotUsername(me.Username)

	logger.Info("bot started", "bot_username", me.Username, "workers", cfg.TelegramWorkers)
	telegramBot.Start(ctx)
	logger.Info("bot stopped")
	return ctx.Err()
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
