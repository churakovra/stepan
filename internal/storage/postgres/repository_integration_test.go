package postgres

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stepan/internal/domain"
)

func TestRepositoryIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := Migrate(ctx, pool, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE items, chat_settings RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}

	repo := New(pool, 5*time.Second)
	item, err := repo.Create(ctx, -100, "Сок", domain.CategoryFood, domain.Author{ID: 7, Name: "Иван"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpdateText(ctx, -200, item.ID, "Чужая запись"); err == nil {
		t.Fatal("another chat updated the item")
	}
	items, err := repo.List(ctx, -100)
	if err != nil || len(items) != 1 {
		t.Fatalf("list = %#v, err = %v", items, err)
	}
	if err := repo.Delete(ctx, -100, item.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetPinnedMessageID(ctx, -100, 55); err != nil {
		t.Fatal(err)
	}
	messageID, err := repo.PinnedMessageID(ctx, -100)
	if err != nil || messageID != 55 {
		t.Fatalf("pinned message ID = %d, err = %v", messageID, err)
	}
	if err := repo.ClearPinnedMessageID(ctx, -100); err != nil {
		t.Fatal(err)
	}
}
