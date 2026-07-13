package telegram

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"stepan/internal/domain"
)

type pinnedServiceFake struct {
	items    []domain.Item
	pinnedID int
}

func (s *pinnedServiceFake) Add(context.Context, int64, string, *domain.Category, domain.Author) (domain.Item, error) {
	return domain.Item{}, nil
}
func (s *pinnedServiceFake) List(context.Context, int64) ([]domain.Item, error) {
	return s.items, nil
}
func (s *pinnedServiceFake) Edit(context.Context, int64, int64, string) (domain.Item, error) {
	return domain.Item{}, nil
}
func (s *pinnedServiceFake) Move(context.Context, int64, int64, domain.Category) (domain.Item, error) {
	return domain.Item{}, nil
}
func (s *pinnedServiceFake) Delete(context.Context, int64, int64) error { return nil }
func (s *pinnedServiceFake) PinnedMessageID(context.Context, int64) (int, error) {
	if s.pinnedID == 0 {
		return 0, domain.ErrNotFound
	}
	return s.pinnedID, nil
}
func (s *pinnedServiceFake) SetPinnedMessageID(_ context.Context, _ int64, id int) error {
	s.pinnedID = id
	return nil
}
func (s *pinnedServiceFake) ClearPinnedMessageID(context.Context, int64) error {
	s.pinnedID = 0
	return nil
}

type pinnedBotFake struct {
	editErr       error
	editedMessage int
	sent          int
	pinned        int
	unpinned      int
}

func (b *pinnedBotFake) SendMessage(_ context.Context, _ *bot.SendMessageParams) (*models.Message, error) {
	b.sent++
	return &models.Message{ID: 99}, nil
}
func (b *pinnedBotFake) EditMessageText(_ context.Context, params *bot.EditMessageTextParams) (*models.Message, error) {
	b.editedMessage = params.MessageID
	return nil, b.editErr
}
func (b *pinnedBotFake) PinChatMessage(_ context.Context, params *bot.PinChatMessageParams) (bool, error) {
	b.pinned = params.MessageID
	return true, nil
}
func (b *pinnedBotFake) UnpinChatMessage(_ context.Context, params *bot.UnpinChatMessageParams) (bool, error) {
	b.unpinned = params.MessageID
	return true, nil
}

func TestRefreshPinnedEditsStoredMessage(t *testing.T) {
	t.Parallel()
	service := &pinnedServiceFake{
		pinnedID: 10,
		items:    []domain.Item{{ID: 1, Text: "Сок", Category: domain.CategoryFood, AuthorName: "Иван"}},
	}
	client := &pinnedBotFake{}
	handler := NewHandler(service, discardLogger())

	handler.refreshPinned(context.Background(), client, -100, discardLogger())

	if client.editedMessage != 10 || client.sent != 0 {
		t.Fatalf("edited=%d sent=%d", client.editedMessage, client.sent)
	}
}

func TestRefreshPinnedReplacesDeletedMessage(t *testing.T) {
	t.Parallel()
	service := &pinnedServiceFake{pinnedID: 10}
	client := &pinnedBotFake{editErr: errors.New("bad request, message to edit not found")}
	handler := NewHandler(service, discardLogger())

	handler.refreshPinned(context.Background(), client, -100, discardLogger())

	if client.sent != 1 || client.pinned != 99 || service.pinnedID != 99 {
		t.Fatalf("sent=%d pinned=%d stored=%d", client.sent, client.pinned, service.pinnedID)
	}
}

func TestRefreshPinnedDoesNotDuplicateOnTransientError(t *testing.T) {
	t.Parallel()
	service := &pinnedServiceFake{pinnedID: 10}
	client := &pinnedBotFake{editErr: errors.New("network timeout")}
	handler := NewHandler(service, discardLogger())

	handler.refreshPinned(context.Background(), client, -100, discardLogger())

	if client.sent != 0 || service.pinnedID != 10 {
		t.Fatalf("sent=%d stored=%d", client.sent, service.pinnedID)
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
