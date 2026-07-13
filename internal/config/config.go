package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	BotToken         string
	DatabaseURL      string
	LogLevel         string
	LogFormat        string
	DatabaseMaxConns int32
	DatabaseMinConns int32
	TelegramWorkers  int
	MaxItemLength    int
	QueryTimeout     time.Duration
	StartupTimeout   time.Duration
}

func Load() (Config, error) {
	_ = godotenv.Load()

	cfg := Config{
		BotToken:         strings.TrimSpace(os.Getenv("BOT_TOKEN")),
		DatabaseURL:      strings.TrimSpace(os.Getenv("DATABASE_URL")),
		LogLevel:         envOr("LOG_LEVEL", "info"),
		LogFormat:        envOr("LOG_FORMAT", "json"),
		DatabaseMaxConns: int32(intEnv("DATABASE_MAX_CONNS", 10)),
		DatabaseMinConns: int32(intEnv("DATABASE_MIN_CONNS", 1)),
		TelegramWorkers:  intEnv("TELEGRAM_WORKERS", 4),
		MaxItemLength:    intEnv("MAX_ITEM_LENGTH", 300),
		QueryTimeout:     durationEnv("QUERY_TIMEOUT", 5*time.Second),
		StartupTimeout:   durationEnv("STARTUP_TIMEOUT", 30*time.Second),
	}

	return validateCfg(cfg)
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return strings.ToLower(value)
	}
	return fallback
}

func intEnv(key string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil {
		return fallback
	}
	return value
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	value, err := time.ParseDuration(strings.TrimSpace(os.Getenv(key)))
	if err != nil {
		return fallback
	}
	return value
}

func validateCfg(cfg Config) (Config, error) {
	var missing []string
	if cfg.BotToken == "" {
		missing = append(missing, "BOT_TOKEN")
	}
	if cfg.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("required environment variables are missing: %s", strings.Join(missing, ", "))
	}
	if cfg.LogFormat != "json" && cfg.LogFormat != "text" {
		return Config{}, errors.New("LOG_FORMAT must be json or text")
	}
	if cfg.LogLevel != "debug" && cfg.LogLevel != "info" && cfg.LogLevel != "warn" && cfg.LogLevel != "error" {
		return Config{}, errors.New("LOG_LEVEL must be debug, info, warn, or error")
	}
	if cfg.TelegramWorkers < 1 || cfg.MaxItemLength < 1 || cfg.DatabaseMaxConns < 1 {
		return Config{}, errors.New("worker, item length, and connection limits must be positive")
	}
	if cfg.DatabaseMinConns < 0 || cfg.DatabaseMinConns > cfg.DatabaseMaxConns {
		return Config{}, errors.New("DATABASE_MIN_CONNS must be between zero and DATABASE_MAX_CONNS")
	}
	return cfg, nil
}
