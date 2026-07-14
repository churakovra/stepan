package config

import (
	"errors"
	"fmt"
	"net"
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
	DatabaseMaxConns int
	DatabaseMinConns int
	TelegramWorkers  int
	MaxItemLength    int
	QueryTimeout     time.Duration
	StartupTimeout   time.Duration
	ShutdownTimeout  time.Duration
	HealthAddr       string
}

func Load() (Config, error) {
	_ = godotenv.Load()

	databaseMaxConns, maxConnsErr := intEnv("DATABASE_MAX_CONNS", 10)
	databaseMinConns, minConnsErr := intEnv("DATABASE_MIN_CONNS", 1)
	telegramWorkers, workersErr := intEnv("TELEGRAM_WORKERS", 4)
	maxItemLength, itemLengthErr := intEnv("MAX_ITEM_LENGTH", 300)
	queryTimeout, queryTimeoutErr := durationEnv("QUERY_TIMEOUT", 5*time.Second)
	startupTimeout, startupTimeoutErr := durationEnv("STARTUP_TIMEOUT", 30*time.Second)
	shutdownTimeout, shutdownTimeoutErr := durationEnv("SHUTDOWN_TIMEOUT", 15*time.Second)

	if err := errors.Join(
		maxConnsErr,
		minConnsErr,
		workersErr,
		itemLengthErr,
		queryTimeoutErr,
		startupTimeoutErr,
		shutdownTimeoutErr,
	); err != nil {
		return Config{}, err
	}

	cfg := Config{
		BotToken:         strings.TrimSpace(os.Getenv("BOT_TOKEN")),
		DatabaseURL:      strings.TrimSpace(os.Getenv("DATABASE_URL")),
		LogLevel:         envOr("LOG_LEVEL", "info"),
		LogFormat:        envOr("LOG_FORMAT", "json"),
		DatabaseMaxConns: databaseMaxConns,
		DatabaseMinConns: databaseMinConns,
		TelegramWorkers:  telegramWorkers,
		MaxItemLength:    maxItemLength,
		QueryTimeout:     queryTimeout,
		StartupTimeout:   startupTimeout,
		ShutdownTimeout:  shutdownTimeout,
		HealthAddr:       stringEnv("HEALTH_ADDR", ":8080"),
	}

	return validateCfg(cfg)
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return strings.ToLower(value)
	}
	return fallback
}

func stringEnv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func intEnv(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return parsed, nil
}

func durationEnv(key string, fallback time.Duration) (time.Duration, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a duration: %w", key, err)
	}
	return parsed, nil
}

func validateCfg(cfg Config) (Config, error) {
	var missing []string
	if cfg.BotToken == "" {
		missing = append(missing, "BOT_TOKEN")
	}
	if cfg.DatabaseURL == "" && !postgresEnvironmentConfigured() {
		missing = append(missing, "DATABASE_URL or PGHOST/PGDATABASE/PGUSER")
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
	if cfg.TelegramWorkers < 1 || cfg.TelegramWorkers > 128 {
		return Config{}, errors.New("TELEGRAM_WORKERS must be between 1 and 128")
	}
	if cfg.MaxItemLength < 1 || cfg.MaxItemLength > 3000 {
		return Config{}, errors.New("MAX_ITEM_LENGTH must be between 1 and 3000")
	}
	if cfg.DatabaseMaxConns < 1 || cfg.DatabaseMaxConns > 1000 {
		return Config{}, errors.New("DATABASE_MAX_CONNS must be between 1 and 1000")
	}
	if cfg.DatabaseMinConns < 0 || cfg.DatabaseMinConns > cfg.DatabaseMaxConns {
		return Config{}, errors.New("DATABASE_MIN_CONNS must be between zero and DATABASE_MAX_CONNS")
	}
	if cfg.QueryTimeout <= 0 || cfg.StartupTimeout <= 0 || cfg.ShutdownTimeout <= 0 {
		return Config{}, errors.New("QUERY_TIMEOUT, STARTUP_TIMEOUT, and SHUTDOWN_TIMEOUT must be positive")
	}
	if err := validateListenAddr(cfg.HealthAddr); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func postgresEnvironmentConfigured() bool {
	for _, key := range []string{"PGHOST", "PGDATABASE", "PGUSER"} {
		if strings.TrimSpace(os.Getenv(key)) == "" {
			return false
		}
	}
	return true
}

func validateListenAddr(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("HEALTH_ADDR must be a host:port listen address: %w", err)
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return errors.New("HEALTH_ADDR port must be between 1 and 65535")
	}
	return nil
}
