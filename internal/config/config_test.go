package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	t.Setenv("BOT_TOKEN", "123:secret")
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("PGHOST", "")
	t.Setenv("LOG_FORMAT", "text")
	t.Setenv("TELEGRAM_WORKERS", "8")
	t.Setenv("SHUTDOWN_TIMEOUT", "20s")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LogFormat != "text" || cfg.TelegramWorkers != 8 || cfg.ShutdownTimeout != 20*time.Second {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}

func TestLoadRejectsInvalidLogFormat(t *testing.T) {
	t.Setenv("BOT_TOKEN", "123:secret")
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("PGHOST", "")
	t.Setenv("LOG_FORMAT", "xml")
	if _, err := Load(); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestLoadRejectsMalformedValues(t *testing.T) {
	t.Setenv("BOT_TOKEN", "123:secret")
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("PGHOST", "")
	t.Setenv("TELEGRAM_WORKERS", "many")
	t.Setenv("QUERY_TIMEOUT", "eventually")

	_, err := Load()
	if err == nil {
		t.Fatal("expected parsing errors")
	}
	for _, key := range []string{"TELEGRAM_WORKERS", "QUERY_TIMEOUT"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error %q does not mention %s", err, key)
		}
	}
}

func TestLoadSupportsPostgresEnvironment(t *testing.T) {
	t.Setenv("BOT_TOKEN", "123:secret")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("PGHOST", "postgres")
	t.Setenv("PGDATABASE", "stepan")
	t.Setenv("PGUSER", "stepan")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL != "" {
		t.Fatalf("database URL = %q, want empty so pgx reads PG* variables", cfg.DatabaseURL)
	}
}

func TestLoadRejectsPartialPostgresEnvironment(t *testing.T) {
	t.Setenv("BOT_TOKEN", "123:secret")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("PGHOST", "postgres")
	t.Setenv("PGDATABASE", "")
	t.Setenv("PGUSER", "stepan")

	if _, err := Load(); err == nil {
		t.Fatal("expected missing database configuration error")
	}
}

func TestLoadRejectsUnsafeLimits(t *testing.T) {
	t.Setenv("BOT_TOKEN", "123:secret")
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("PGHOST", "")
	t.Setenv("TELEGRAM_WORKERS", "10000")

	if _, err := Load(); err == nil {
		t.Fatal("expected worker limit error")
	}
}
