package telegram

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/go-telegram/bot/models"

	"stepan/internal/domain"
)

func renderList(items []domain.Item) []string {
	grouped := make(map[domain.Category][]domain.Item, len(domain.Categories))
	for _, item := range items {
		grouped[item.Category] = append(grouped[item.Category], item)
	}

	sections := make([]string, 0, len(domain.Categories))
	for _, category := range domain.Categories {
		categoryItems := grouped[category]
		if len(categoryItems) == 0 {
			continue
		}
		var section strings.Builder
		fmt.Fprintf(&section, "%s\n", category)
		for _, item := range categoryItems {
			fmt.Fprintf(&section, "#%d · %s — %s\n", item.ID, item.Text, item.AuthorName)
		}
		sections = append(sections, strings.TrimSpace(section.String()))
	}

	chunks := []string{"Список для отпуска"}
	for _, section := range sections {
		candidate := chunks[len(chunks)-1] + "\n\n" + section
		if utf8.RuneCountInString(candidate) <= maxTelegramMessage {
			chunks[len(chunks)-1] = candidate
			continue
		}
		if utf8.RuneCountInString(section) <= maxTelegramMessage {
			chunks = append(chunks, section)
			continue
		}
		chunks = append(chunks, splitLongText(section, maxTelegramMessage)...)
	}
	return chunks
}

func renderPinnedList(items []domain.Item) string {
	if len(items) == 0 {
		return "Список для отпуска\n\nПока пусто."
	}
	chunks := renderList(items)
	if len(chunks) == 1 {
		return chunks[0]
	}
	suffix := "\n\nПоказана часть списка. Полный список: /list"
	limit := maxTelegramMessage - len([]rune(suffix))
	first := []rune(chunks[0])
	if len(first) > limit {
		first = first[:limit]
	}
	return strings.TrimSpace(string(first)) + suffix
}

func splitLongText(text string, limit int) []string {
	var chunks []string
	var current strings.Builder
	for _, line := range strings.Split(text, "\n") {
		if utf8.RuneCountInString(line) > limit {
			lineRunes := []rune(line)
			for len(lineRunes) > limit {
				if current.Len() > 0 {
					chunks = append(chunks, strings.TrimSpace(current.String()))
					current.Reset()
				}
				chunks = append(chunks, string(lineRunes[:limit]))
				lineRunes = lineRunes[limit:]
			}
			line = string(lineRunes)
		}
		candidate := current.String()
		if candidate != "" {
			candidate += "\n"
		}
		candidate += line
		if utf8.RuneCountInString(candidate) > limit {
			chunks = append(chunks, strings.TrimSpace(current.String()))
			current.Reset()
		}
		if current.Len() > 0 {
			current.WriteByte('\n')
		}
		current.WriteString(line)
	}
	if current.Len() > 0 {
		chunks = append(chunks, strings.TrimSpace(current.String()))
	}
	return chunks
}

func pickerKeyboard(action string, items []domain.Item) *models.InlineKeyboardMarkup {
	if len(items) > maxPickerItems {
		items = items[:maxPickerItems]
	}
	rows := make([][]models.InlineKeyboardButton, 0, len(items)+1)
	for _, item := range items {
		label := fmt.Sprintf("#%d · %s", item.ID, truncate(item.Text, 40))
		rows = append(rows, []models.InlineKeyboardButton{{Text: label, CallbackData: fmt.Sprintf("select:%s:%d", action, item.ID)}})
	}
	rows = append(rows, []models.InlineKeyboardButton{{Text: "Отмена", CallbackData: "cancel:0"}})
	return &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func confirmationKeyboard(id int64) *models.InlineKeyboardMarkup {
	return &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{
		{Text: "Удалить", CallbackData: fmt.Sprintf("delete:%d", id)},
		{Text: "Отмена", CallbackData: "cancel:0"},
	}}}
}

func categoryKeyboard(id int64) *models.InlineKeyboardMarkup {
	rows := make([][]models.InlineKeyboardButton, 0, 4)
	for i := 0; i < len(domain.Categories); i += 2 {
		row := make([]models.InlineKeyboardButton, 0, 2)
		for j := i; j < i+2 && j < len(domain.Categories); j++ {
			row = append(row, models.InlineKeyboardButton{Text: string(domain.Categories[j]), CallbackData: fmt.Sprintf("move:%d:%d", id, j)})
		}
		rows = append(rows, row)
	}
	rows = append(rows, []models.InlineKeyboardButton{{Text: "Отмена", CallbackData: "cancel:0"}})
	return &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit-1]) + "…"
}
