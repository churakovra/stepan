package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"stepan/internal/domain"
)

type pinnedBot interface {
	SendMessage(context.Context, *bot.SendMessageParams) (*models.Message, error)
	EditMessageText(context.Context, *bot.EditMessageTextParams) (*models.Message, error)
	PinChatMessage(context.Context, *bot.PinChatMessageParams) (bool, error)
	UnpinChatMessage(context.Context, *bot.UnpinChatMessageParams) (bool, error)
}

func (h *Handler) pinList(ctx context.Context, b pinnedBot, chatID int64, log *slog.Logger) {
	lock := h.pinLock(chatID)
	lock.Lock()
	defer lock.Unlock()

	items, err := h.service.List(ctx, chatID)
	if err != nil {
		log.Error("build pinned list failed", "error", err)
		sendPinnedText(ctx, b, chatID, genericErrorText, log)
		return
	}
	text := renderPinnedList(items)
	messageID, err := h.service.PinnedMessageID(ctx, chatID)
	if err == nil {
		_, editErr := b.EditMessageText(ctx, &bot.EditMessageTextParams{ChatID: chatID, MessageID: messageID, Text: text})
		if editErr == nil || isMessageNotModified(editErr) {
			if _, err = b.PinChatMessage(ctx, &bot.PinChatMessageParams{ChatID: chatID, MessageID: messageID, DisableNotification: true}); err != nil {
				log.Error("pin existing list failed", "pinned_message_id", messageID, "error", err)
				sendPinnedText(ctx, b, chatID, "Не удалось закрепить список. Проверьте права бота.", log)
				return
			}
			log.Info("pinned list enabled", "pinned_message_id", messageID)
			sendPinnedText(ctx, b, chatID, "Автообновление закреплённого списка включено.", log)
			return
		} else if !isMissingEditableMessage(editErr) {
			log.Error("edit existing pinned list failed", "pinned_message_id", messageID, "error", editErr)
			sendPinnedText(ctx, b, chatID, genericErrorText, log)
			return
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		log.Error("load pinned message failed", "error", err)
		sendPinnedText(ctx, b, chatID, genericErrorText, log)
		return
	}

	if err := h.createAndPin(ctx, b, chatID, text); err != nil {
		log.Error("enable pinned list failed", "error", err)
		sendPinnedText(ctx, b, chatID, "Не удалось закрепить список. Проверьте, что бот является администратором и может закреплять сообщения.", log)
		return
	}
	log.Info("pinned list enabled")
	sendPinnedText(ctx, b, chatID, "Автообновление закреплённого списка включено.", log)
}

func (h *Handler) unpinList(ctx context.Context, b pinnedBot, chatID int64, log *slog.Logger) {
	lock := h.pinLock(chatID)
	lock.Lock()
	defer lock.Unlock()

	messageID, err := h.service.PinnedMessageID(ctx, chatID)
	if errors.Is(err, domain.ErrNotFound) {
		sendPinnedText(ctx, b, chatID, "Автообновление закреплённого списка уже отключено.", log)
		return
	}
	if err != nil {
		log.Error("load pinned message failed", "error", err)
		sendPinnedText(ctx, b, chatID, genericErrorText, log)
		return
	}
	_, unpinErr := b.UnpinChatMessage(ctx, &bot.UnpinChatMessageParams{ChatID: chatID, MessageID: messageID})
	if unpinErr != nil && !isMissingEditableMessage(unpinErr) {
		log.Error("unpin list failed", "pinned_message_id", messageID, "error", unpinErr)
		sendPinnedText(ctx, b, chatID, "Не удалось открепить список. Проверьте права бота.", log)
		return
	}
	if err := h.service.ClearPinnedMessageID(ctx, chatID); err != nil {
		log.Error("clear pinned message failed", "pinned_message_id", messageID, "error", err)
		sendPinnedText(ctx, b, chatID, genericErrorText, log)
		return
	}
	log.Info("pinned list disabled", "pinned_message_id", messageID)
	sendPinnedText(ctx, b, chatID, "Автообновление закреплённого списка отключено.", log)
}

func (h *Handler) refreshPinned(ctx context.Context, b pinnedBot, chatID int64, log *slog.Logger) {
	lock := h.pinLock(chatID)
	lock.Lock()
	defer lock.Unlock()

	messageID, err := h.service.PinnedMessageID(ctx, chatID)
	if errors.Is(err, domain.ErrNotFound) {
		return
	}
	if err != nil {
		log.Error("load pinned message failed", "error", err)
		return
	}
	items, err := h.service.List(ctx, chatID)
	if err != nil {
		log.Error("build pinned list failed", "error", err)
		return
	}
	text := renderPinnedList(items)
	_, err = b.EditMessageText(ctx, &bot.EditMessageTextParams{ChatID: chatID, MessageID: messageID, Text: text})
	if err == nil || isMessageNotModified(err) {
		if _, pinErr := b.PinChatMessage(ctx, &bot.PinChatMessageParams{ChatID: chatID, MessageID: messageID, DisableNotification: true}); pinErr != nil {
			log.Error("keep list pinned failed", "pinned_message_id", messageID, "error", pinErr)
			return
		}
		log.Info("pinned list refreshed", "pinned_message_id", messageID, "item_count", len(items))
		return
	}
	if !isMissingEditableMessage(err) {
		log.Error("refresh pinned list failed", "pinned_message_id", messageID, "error", err)
		return
	}
	if err := h.createAndPin(ctx, b, chatID, text); err != nil {
		log.Error("replace pinned list failed", "old_pinned_message_id", messageID, "error", err)
		return
	}
	log.Info("missing pinned list replaced", "old_pinned_message_id", messageID)
}

func (h *Handler) createAndPin(ctx context.Context, b pinnedBot, chatID int64, text string) error {
	message, err := b.SendMessage(ctx, &bot.SendMessageParams{ChatID: chatID, Text: text})
	if err != nil {
		return fmt.Errorf("send pinned list: %w", err)
	}
	if _, err = b.PinChatMessage(ctx, &bot.PinChatMessageParams{ChatID: chatID, MessageID: message.ID, DisableNotification: true}); err != nil {
		return fmt.Errorf("pin list message: %w", err)
	}
	if err = h.service.SetPinnedMessageID(ctx, chatID, message.ID); err != nil {
		_, _ = b.UnpinChatMessage(ctx, &bot.UnpinChatMessageParams{ChatID: chatID, MessageID: message.ID})
		return fmt.Errorf("save pinned message ID: %w", err)
	}
	return nil
}

func (h *Handler) pinLock(chatID int64) *sync.Mutex {
	return &h.pinLocks[uint64(chatID)%uint64(len(h.pinLocks))]
}

func sendPinnedText(ctx context.Context, b pinnedBot, chatID int64, text string, log *slog.Logger) {
	if _, err := b.SendMessage(ctx, &bot.SendMessageParams{ChatID: chatID, Text: text}); err != nil {
		log.Error("send telegram message failed", "error", err)
	}
}

func isMessageNotModified(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "message is not modified")
}

func isMissingEditableMessage(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "message to edit not found") ||
		strings.Contains(message, "message can't be edited") ||
		strings.Contains(message, "message_id_invalid") ||
		strings.Contains(message, "message to unpin not found") ||
		strings.Contains(message, "message is not pinned")
}
