package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"stepan/internal/domain"
	"stepan/internal/service"
)

const (
	maxTelegramMessage = 3900
	maxPickerItems     = 40
)

type itemService interface {
	Add(context.Context, int64, string, *domain.Category, domain.Author) (domain.Item, error)
	List(context.Context, int64) ([]domain.Item, error)
	Edit(context.Context, int64, int64, string) (domain.Item, error)
	Move(context.Context, int64, int64, domain.Category) (domain.Item, error)
	Delete(context.Context, int64, int64) error
	PinnedMessageID(context.Context, int64) (int, error)
	SetPinnedMessageID(context.Context, int64, int) error
	ClearPinnedMessageID(context.Context, int64) error
}

type Handler struct {
	service     itemService
	logger      *slog.Logger
	botUsername string
	pinLocks    [64]sync.Mutex
}

func NewHandler(service itemService, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func (h *Handler) SetBotUsername(username string) {
	h.botUsername = strings.TrimPrefix(strings.TrimSpace(username), "@")
}

func (h *Handler) Handle(ctx context.Context, b *bot.Bot, update *models.Update) {
	if update == nil {
		return
	}
	if update.CallbackQuery != nil {
		h.handleCallback(ctx, b, update.CallbackQuery)
		return
	}
	if update.Message == nil || !isGroup(update.Message.Chat.Type) || update.Message.From == nil {
		return
	}

	command, args, ok := parseMessage(update.Message.Text, h.botUsername)
	if !ok {
		return
	}
	log := h.logger.With(
		"chat_id", update.Message.Chat.ID,
		"user_id", update.Message.From.ID,
		"update_id", update.ID,
		"command", command,
	)
	log.Debug("command parsed", "text_length", len([]rune(args)))

	switch command {
	case "add":
		h.add(ctx, b, update.Message, args, log)
	case "list":
		h.list(ctx, b, update.Message.Chat.ID, log)
	case "edit":
		h.edit(ctx, b, update.Message, args, log)
	case "move":
		h.move(ctx, b, update.Message, args, log)
	case "delete":
		h.deletePrompt(ctx, b, update.Message.Chat.ID, args, log)
	case "pinlist":
		h.pinList(ctx, b, update.Message.Chat.ID, log)
	case "unpinlist":
		h.unpinList(ctx, b, update.Message.Chat.ID, log)
	case "help", "start":
		h.send(ctx, b, update.Message.Chat.ID, helpText, nil, log)
	default:
		log.Warn("unknown command")
		h.send(ctx, b, update.Message.Chat.ID, "Неизвестная команда. Используйте /help.", nil, log)
	}
}

func (h *Handler) add(ctx context.Context, b *bot.Bot, message *models.Message, args string, log *slog.Logger) {
	text, category, err := parseAddArgs(args)
	if err != nil {
		h.userError(ctx, b, message.Chat.ID, err, log)
		return
	}
	started := time.Now()
	item, err := h.service.Add(ctx, message.Chat.ID, text, category, authorFrom(message.From))
	if err != nil {
		h.operationError(ctx, b, message.Chat.ID, "add", err, log)
		return
	}
	log.Info("item added", "item_id", item.ID, "category", item.Category, "text_length", len([]rune(item.Text)), "duration", time.Since(started))
	h.send(ctx, b, message.Chat.ID, fmt.Sprintf("Добавлено: #%d · %s · %s", item.ID, item.Category, item.Text), nil, log)
	h.refreshPinned(ctx, b, message.Chat.ID, log)
}

func (h *Handler) list(ctx context.Context, b *bot.Bot, chatID int64, log *slog.Logger) {
	started := time.Now()
	items, err := h.service.List(ctx, chatID)
	if err != nil {
		h.operationError(ctx, b, chatID, "list", err, log)
		return
	}
	if len(items) == 0 {
		h.send(ctx, b, chatID, "Список пока пуст. Добавьте запись через /add или упоминание бота.", nil, log)
		return
	}
	for _, chunk := range renderList(items) {
		h.send(ctx, b, chatID, chunk, nil, log)
	}
	log.Info("items listed", "item_count", len(items), "duration", time.Since(started))
}

func (h *Handler) edit(ctx context.Context, b *bot.Bot, message *models.Message, args string, log *slog.Logger) {
	if strings.TrimSpace(args) == "" {
		h.sendPicker(ctx, b, message.Chat.ID, "edit", "Выберите запись для изменения:", log)
		return
	}
	id, rest, err := parseIDAndRest(args)
	if err != nil || rest == "" {
		h.userError(ctx, b, message.Chat.ID, errors.New("формат: /edit <id> <новый текст>"), log)
		return
	}
	started := time.Now()
	item, err := h.service.Edit(ctx, message.Chat.ID, id, rest)
	if err != nil {
		h.operationError(ctx, b, message.Chat.ID, "edit", err, log)
		return
	}
	log.Info("item edited", "item_id", item.ID, "text_length", len([]rune(item.Text)), "duration", time.Since(started))
	h.send(ctx, b, message.Chat.ID, fmt.Sprintf("Запись #%d изменена.", item.ID), nil, log)
	h.refreshPinned(ctx, b, message.Chat.ID, log)
}

func (h *Handler) move(ctx context.Context, b *bot.Bot, message *models.Message, args string, log *slog.Logger) {
	if strings.TrimSpace(args) == "" {
		h.sendPicker(ctx, b, message.Chat.ID, "move", "Выберите запись для перемещения:", log)
		return
	}
	id, rest, err := parseIDAndRest(args)
	if err != nil || rest == "" {
		h.userError(ctx, b, message.Chat.ID, errors.New("формат: /move <id> <категория>"), log)
		return
	}
	category, ok := service.ParseCategory(rest)
	if !ok {
		h.userError(ctx, b, message.Chat.ID, service.ErrInvalidCategory, log)
		return
	}
	h.executeMove(ctx, b, message.Chat.ID, id, category, log)
}

func (h *Handler) deletePrompt(ctx context.Context, b *bot.Bot, chatID int64, args string, log *slog.Logger) {
	if strings.TrimSpace(args) == "" {
		h.sendPicker(ctx, b, chatID, "delete", "Выберите запись для удаления:", log)
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(args), 10, 64)
	if err != nil || id < 1 {
		h.userError(ctx, b, chatID, errors.New("формат: /delete <id>"), log)
		return
	}
	h.send(ctx, b, chatID, fmt.Sprintf("Удалить запись #%d?", id), confirmationKeyboard(id), log)
}

func (h *Handler) sendPicker(ctx context.Context, b *bot.Bot, chatID int64, action, prompt string, log *slog.Logger) {
	items, err := h.service.List(ctx, chatID)
	if err != nil {
		h.operationError(ctx, b, chatID, action, err, log)
		return
	}
	if len(items) == 0 {
		h.send(ctx, b, chatID, "Список пока пуст.", nil, log)
		return
	}
	keyboard := pickerKeyboard(action, items)
	if len(items) > maxPickerItems {
		prompt += fmt.Sprintf("\nПоказаны первые %d записей; остальные доступны командой с ID.", maxPickerItems)
	}
	h.send(ctx, b, chatID, prompt, keyboard, log)
}

func (h *Handler) handleCallback(ctx context.Context, b *bot.Bot, callback *models.CallbackQuery) {
	if callback.Message.Message == nil || !isGroup(callback.Message.Message.Chat.Type) {
		h.answerCallback(ctx, b, callback.ID, "Сообщение больше недоступно", true)
		return
	}
	message := callback.Message.Message
	chatID := message.Chat.ID
	parts := strings.Split(callback.Data, ":")
	log := h.logger.With("chat_id", chatID, "user_id", callback.From.ID, "callback", callback.Data)
	if len(parts) < 2 {
		log.Warn("unknown callback")
		h.answerCallback(ctx, b, callback.ID, "Неизвестное действие", true)
		return
	}

	switch parts[0] {
	case "select":
		h.handleSelection(ctx, b, callback, message, parts, log)
	case "delete":
		h.handleDeleteCallback(ctx, b, callback, message, parts, log)
	case "move":
		h.handleMoveCallback(ctx, b, callback, message, parts, log)
	case "cancel":
		h.answerCallback(ctx, b, callback.ID, "Отменено", false)
		h.editBotMessage(ctx, b, message, "Действие отменено.", nil, log)
	default:
		log.Warn("unknown callback")
		h.answerCallback(ctx, b, callback.ID, "Неизвестное действие", true)
	}
}

func (h *Handler) handleSelection(ctx context.Context, b *bot.Bot, callback *models.CallbackQuery, message *models.Message, parts []string, log *slog.Logger) {
	if len(parts) != 3 {
		h.answerCallback(ctx, b, callback.ID, "Некорректное действие", true)
		return
	}
	id, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		h.answerCallback(ctx, b, callback.ID, "Некорректный ID", true)
		return
	}
	h.answerCallback(ctx, b, callback.ID, "Выбрано", false)
	switch parts[1] {
	case "edit":
		h.editBotMessage(ctx, b, message, fmt.Sprintf("Чтобы изменить запись #%d, отправьте:\n/edit %d новый текст", id, id), nil, log)
	case "delete":
		h.editBotMessage(ctx, b, message, fmt.Sprintf("Удалить запись #%d?", id), confirmationKeyboard(id), log)
	case "move":
		h.editBotMessage(ctx, b, message, fmt.Sprintf("Куда переместить запись #%d?", id), categoryKeyboard(id), log)
	default:
		log.Warn("unknown selection action")
	}
}

func (h *Handler) handleDeleteCallback(ctx context.Context, b *bot.Bot, callback *models.CallbackQuery, message *models.Message, parts []string, log *slog.Logger) {
	if len(parts) != 2 {
		h.answerCallback(ctx, b, callback.ID, "Некорректное действие", true)
		return
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		h.answerCallback(ctx, b, callback.ID, "Некорректный ID", true)
		return
	}
	started := time.Now()
	if err := h.service.Delete(ctx, message.Chat.ID, id); err != nil {
		h.answerCallback(ctx, b, callback.ID, errorText(err), true)
		log.Error("delete failed", "item_id", id, "duration", time.Since(started), "error", err)
		return
	}
	h.answerCallback(ctx, b, callback.ID, "Удалено", false)
	h.editBotMessage(ctx, b, message, fmt.Sprintf("Запись #%d удалена.", id), nil, log)
	log.Info("item deleted", "item_id", id, "duration", time.Since(started))
	h.refreshPinned(ctx, b, message.Chat.ID, log)
}

func (h *Handler) handleMoveCallback(ctx context.Context, b *bot.Bot, callback *models.CallbackQuery, message *models.Message, parts []string, log *slog.Logger) {
	if len(parts) != 3 {
		h.answerCallback(ctx, b, callback.ID, "Некорректное действие", true)
		return
	}
	id, idErr := strconv.ParseInt(parts[1], 10, 64)
	index, indexErr := strconv.Atoi(parts[2])
	if idErr != nil || indexErr != nil || index < 0 || index >= len(domain.Categories) {
		h.answerCallback(ctx, b, callback.ID, "Некорректные данные", true)
		return
	}
	category := domain.Categories[index]
	started := time.Now()
	item, err := h.service.Move(ctx, message.Chat.ID, id, category)
	if err != nil {
		h.answerCallback(ctx, b, callback.ID, errorText(err), true)
		log.Error("move failed", "item_id", id, "duration", time.Since(started), "error", err)
		return
	}
	h.answerCallback(ctx, b, callback.ID, "Перемещено", false)
	h.editBotMessage(ctx, b, message, fmt.Sprintf("Запись #%d перемещена в «%s».", item.ID, item.Category), nil, log)
	log.Info("item moved", "item_id", item.ID, "category", item.Category, "duration", time.Since(started))
	h.refreshPinned(ctx, b, message.Chat.ID, log)
}

func (h *Handler) executeMove(ctx context.Context, b *bot.Bot, chatID, id int64, category domain.Category, log *slog.Logger) {
	started := time.Now()
	item, err := h.service.Move(ctx, chatID, id, category)
	if err != nil {
		h.operationError(ctx, b, chatID, "move", err, log)
		return
	}
	log.Info("item moved", "item_id", item.ID, "category", item.Category, "duration", time.Since(started))
	h.send(ctx, b, chatID, fmt.Sprintf("Запись #%d перемещена в «%s».", item.ID, item.Category), nil, log)
	h.refreshPinned(ctx, b, chatID, log)
}

func (h *Handler) userError(ctx context.Context, b *bot.Bot, chatID int64, err error, log *slog.Logger) {
	log.Warn("invalid user input", "error", err)
	message := errorText(err)
	if message == genericErrorText {
		message = err.Error()
	}
	h.send(ctx, b, chatID, message, nil, log)
}

func (h *Handler) operationError(ctx context.Context, b *bot.Bot, chatID int64, operation string, err error, log *slog.Logger) {
	if errors.Is(err, service.ErrEmptyText) || errors.Is(err, service.ErrTextTooLong) || errors.Is(err, service.ErrInvalidCategory) || errors.Is(err, service.ErrNotFound) {
		h.userError(ctx, b, chatID, err, log)
		return
	}
	log.Error("operation failed", "operation", operation, "error", err)
	h.send(ctx, b, chatID, "Не удалось выполнить действие. Попробуйте позже.", nil, log)
}

func (h *Handler) send(ctx context.Context, b *bot.Bot, chatID int64, text string, markup models.ReplyMarkup, log *slog.Logger) {
	_, err := b.SendMessage(ctx, &bot.SendMessageParams{ChatID: chatID, Text: text, ReplyMarkup: markup})
	if err != nil {
		log.Error("send telegram message failed", "error", err)
	}
}

func (h *Handler) editBotMessage(ctx context.Context, b *bot.Bot, message *models.Message, text string, markup models.ReplyMarkup, log *slog.Logger) {
	_, err := b.EditMessageText(ctx, &bot.EditMessageTextParams{ChatID: message.Chat.ID, MessageID: message.ID, Text: text, ReplyMarkup: markup})
	if err != nil {
		log.Error("edit telegram message failed", "error", err)
	}
}

func (h *Handler) answerCallback(ctx context.Context, b *bot.Bot, id, text string, alert bool) {
	_, err := b.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: id, Text: text, ShowAlert: alert})
	if err != nil {
		h.logger.Error("answer callback failed", "error", err)
	}
}

func ObservabilityMiddleware(logger *slog.Logger) bot.Middleware {
	return func(next bot.HandlerFunc) bot.HandlerFunc {
		return func(ctx context.Context, b *bot.Bot, update *models.Update) {
			started := time.Now()
			updateID := int64(0)
			if update != nil {
				updateID = update.ID
			}
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.Error("panic recovered", "update_id", updateID, "panic", recovered, "stack", string(debug.Stack()), "duration", time.Since(started))
					return
				}
				logger.Debug("update handled", "update_id", updateID, "duration", time.Since(started))
			}()
			next(ctx, b, update)
		}
	}
}

func authorFrom(user *models.User) domain.Author {
	name := strings.TrimSpace(strings.Join([]string{user.FirstName, user.LastName}, " "))
	if user.Username != "" {
		name = "@" + user.Username
	}
	if name == "" {
		name = strconv.FormatInt(user.ID, 10)
	}
	return domain.Author{ID: user.ID, Name: name}
}

func isGroup(chatType models.ChatType) bool {
	return chatType == models.ChatTypeGroup || chatType == models.ChatTypeSupergroup
}

func errorText(err error) string {
	switch {
	case errors.Is(err, service.ErrEmptyText):
		return "Текст записи не может быть пустым."
	case errors.Is(err, service.ErrTextTooLong):
		return "Текст записи слишком длинный."
	case errors.Is(err, service.ErrInvalidCategory):
		return "Неизвестная категория. Доступны: " + categoryNames()
	case errors.Is(err, service.ErrNotFound):
		return "Запись с таким ID не найдена."
	default:
		return genericErrorText
	}
}

const genericErrorText = "Не удалось выполнить действие. Попробуйте позже."

func categoryNames() string {
	values := make([]string, len(domain.Categories))
	for i, category := range domain.Categories {
		values[i] = string(category)
	}
	return strings.Join(values, ", ")
}

const helpText = `Степан хранит общий список подготовки к отпуску.

Добавить:
@имя_бота Сок
/add Сок
/add Документы | Загранпаспорт

Посмотреть и изменить:
/list — весь список
/edit <id> <новый текст>
/move <id> <категория>
/delete <id>
/pinlist — закрепить и автоматически обновлять список
/unpinlist — отключить закреплённый список

Команды /edit, /move и /delete без ID покажут кнопки выбора записи. Удаление всегда требует подтверждения.`
