package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"stepan/internal/domain"
)

var (
	ErrEmptyText       = errors.New("item text is empty")
	ErrTextTooLong     = errors.New("item text is too long")
	ErrInvalidCategory = errors.New("invalid category")
	ErrNotFound        = domain.ErrNotFound
)

type Repository interface {
	Create(context.Context, int64, string, domain.Category, domain.Author) (domain.Item, error)
	List(context.Context, int64) ([]domain.Item, error)
	UpdateText(context.Context, int64, int64, string) (domain.Item, error)
	Move(context.Context, int64, int64, domain.Category) (domain.Item, error)
	Delete(context.Context, int64, int64) error
	PinnedMessageID(context.Context, int64) (int, error)
	SetPinnedMessageID(context.Context, int64, int) error
	ClearPinnedMessageID(context.Context, int64) error
}

type Classifier interface {
	Classify(string) domain.Category
}

type Service struct {
	repo          Repository
	classifier    Classifier
	maxItemLength int
}

func New(repo Repository, classifier Classifier, maxItemLength int) *Service {
	return &Service{repo: repo, classifier: classifier, maxItemLength: maxItemLength}
}

func (s *Service) Add(ctx context.Context, chatID int64, text string, category *domain.Category, author domain.Author) (domain.Item, error) {
	cleaned, err := s.validateText(text)
	if err != nil {
		return domain.Item{}, err
	}
	selected := s.classifier.Classify(cleaned)
	if category != nil {
		if !ValidCategory(*category) {
			return domain.Item{}, ErrInvalidCategory
		}
		selected = *category
	}
	return s.repo.Create(ctx, chatID, cleaned, selected, author)
}

func (s *Service) List(ctx context.Context, chatID int64) ([]domain.Item, error) {
	return s.repo.List(ctx, chatID)
}

func (s *Service) Edit(ctx context.Context, chatID, id int64, text string) (domain.Item, error) {
	cleaned, err := s.validateText(text)
	if err != nil {
		return domain.Item{}, err
	}
	return s.repo.UpdateText(ctx, chatID, id, cleaned)
}

func (s *Service) Move(ctx context.Context, chatID, id int64, category domain.Category) (domain.Item, error) {
	if !ValidCategory(category) {
		return domain.Item{}, ErrInvalidCategory
	}
	return s.repo.Move(ctx, chatID, id, category)
}

func (s *Service) Delete(ctx context.Context, chatID, id int64) error {
	return s.repo.Delete(ctx, chatID, id)
}

func (s *Service) PinnedMessageID(ctx context.Context, chatID int64) (int, error) {
	return s.repo.PinnedMessageID(ctx, chatID)
}

func (s *Service) SetPinnedMessageID(ctx context.Context, chatID int64, messageID int) error {
	if messageID < 1 {
		return errors.New("invalid pinned message ID")
	}
	return s.repo.SetPinnedMessageID(ctx, chatID, messageID)
}

func (s *Service) ClearPinnedMessageID(ctx context.Context, chatID int64) error {
	return s.repo.ClearPinnedMessageID(ctx, chatID)
}

func (s *Service) validateText(text string) (string, error) {
	text = strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
	if text == "" {
		return "", ErrEmptyText
	}
	if utf8.RuneCountInString(text) > s.maxItemLength {
		return "", fmt.Errorf("%w: maximum is %d characters", ErrTextTooLong, s.maxItemLength)
	}
	return text, nil
}

func ValidCategory(category domain.Category) bool {
	for _, candidate := range domain.Categories {
		if category == candidate {
			return true
		}
	}
	return false
}

func ParseCategory(value string) (domain.Category, bool) {
	normalized := strings.ToLower(strings.TrimSpace(value))
	aliases := map[string]domain.Category{
		"еда": domain.CategoryFood, "еда и напитки": domain.CategoryFood,
		"документы": domain.CategoryDocuments,
		"транспорт": domain.CategoryTransport,
		"жильё":     domain.CategoryAccommodation, "жилье": domain.CategoryAccommodation,
		"развлечения": domain.CategoryActivities,
		"вещи":        domain.CategoryPacking,
		"деньги":      domain.CategoryMoney,
		"другое":      domain.CategoryOther,
	}
	category, ok := aliases[normalized]
	return category, ok
}
