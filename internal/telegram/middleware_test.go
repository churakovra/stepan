package telegram

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

func TestObservabilityMiddlewareRecoversPanic(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	middleware := ObservabilityMiddleware(logger)
	handler := middleware(func(context.Context, *bot.Bot, *models.Update) {
		panic("test panic")
	})

	handler(context.Background(), nil, &models.Update{ID: 42})
}
