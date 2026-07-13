package telegram

import (
	"errors"
	"strconv"
	"strings"

	"stepan/internal/domain"
	"stepan/internal/service"
)

func parseMessage(text, botUsername string) (command, args string, ok bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", "", false
	}
	if strings.HasPrefix(text, "/") {
		first, rest, _ := strings.Cut(text, " ")
		name := strings.TrimPrefix(first, "/")
		if base, target, found := strings.Cut(name, "@"); found {
			if botUsername != "" && !strings.EqualFold(target, botUsername) {
				return "", "", false
			}
			name = base
		}
		return strings.ToLower(name), strings.TrimSpace(rest), true
	}
	if botUsername == "" {
		return "", "", false
	}
	mention := "@" + botUsername
	index := strings.Index(strings.ToLower(text), strings.ToLower(mention))
	if index < 0 {
		return "", "", false
	}
	args = strings.Join(strings.Fields(text[:index]+" "+text[index+len(mention):]), " ")
	return "add", args, true
}

func parseAddArgs(args string) (string, *domain.Category, error) {
	args = strings.TrimSpace(args)
	if args == "" {
		return "", nil, service.ErrEmptyText
	}
	categoryText, text, found := strings.Cut(args, "|")
	if !found {
		return args, nil, nil
	}
	category, ok := service.ParseCategory(categoryText)
	if !ok {
		return "", nil, service.ErrInvalidCategory
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil, service.ErrEmptyText
	}
	return text, &category, nil
}

func parseIDAndRest(args string) (int64, string, error) {
	idText, rest, found := strings.Cut(strings.TrimSpace(args), " ")
	if !found {
		return 0, "", errors.New("missing arguments")
	}
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil || id < 1 {
		return 0, "", errors.New("invalid item ID")
	}
	return id, strings.TrimSpace(rest), nil
}
