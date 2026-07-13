package config

import "testing"

func TestLoad(t *testing.T) {
	t.Setenv("BOT_TOKEN", "123:secret")
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("LOG_FORMAT", "text")
	t.Setenv("TELEGRAM_WORKERS", "8")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LogFormat != "text" || cfg.TelegramWorkers != 8 {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}

func TestLoadRejectsInvalidLogFormat(t *testing.T) {
	t.Setenv("BOT_TOKEN", "123:secret")
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("LOG_FORMAT", "xml")
	if _, err := Load(); err == nil {
		t.Fatal("expected validation error")
	}
}
