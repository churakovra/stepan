package service

import (
	"context"
	"errors"
	"testing"

	"stepan/internal/domain"
)

type fakeRepository struct {
	createdCategory domain.Category
	updatedChatID   int64
	deletedChatID   int64
	pinnedMessageID int
}

func (r *fakeRepository) Create(_ context.Context, chatID int64, text string, category domain.Category, author domain.Author) (domain.Item, error) {
	r.createdCategory = category
	return domain.Item{ID: 1, ChatID: chatID, Text: text, Category: category, AuthorID: author.ID}, nil
}
func (r *fakeRepository) List(context.Context, int64) ([]domain.Item, error) { return nil, nil }
func (r *fakeRepository) UpdateText(_ context.Context, chatID, id int64, text string) (domain.Item, error) {
	r.updatedChatID = chatID
	return domain.Item{ID: id, ChatID: chatID, Text: text}, nil
}
func (r *fakeRepository) Move(_ context.Context, chatID, id int64, category domain.Category) (domain.Item, error) {
	return domain.Item{ID: id, ChatID: chatID, Category: category}, nil
}
func (r *fakeRepository) Delete(_ context.Context, chatID, _ int64) error {
	r.deletedChatID = chatID
	return nil
}
func (r *fakeRepository) PinnedMessageID(context.Context, int64) (int, error) {
	if r.pinnedMessageID == 0 {
		return 0, domain.ErrNotFound
	}
	return r.pinnedMessageID, nil
}
func (r *fakeRepository) SetPinnedMessageID(_ context.Context, _ int64, messageID int) error {
	r.pinnedMessageID = messageID
	return nil
}
func (r *fakeRepository) ClearPinnedMessageID(context.Context, int64) error {
	r.pinnedMessageID = 0
	return nil
}

type fixedClassifier struct{ category domain.Category }

func (c fixedClassifier) Classify(string) domain.Category { return c.category }

func TestAddClassifiesAndNormalizesText(t *testing.T) {
	t.Parallel()
	repo := &fakeRepository{}
	svc := New(repo, fixedClassifier{domain.CategoryFood}, 100)
	item, err := svc.Add(context.Background(), -10, "  Купить   сок ", nil, domain.Author{ID: 5})
	if err != nil {
		t.Fatal(err)
	}
	if item.Text != "Купить сок" || repo.createdCategory != domain.CategoryFood {
		t.Fatalf("unexpected item: %#v", item)
	}
}

func TestAddManualCategoryOverridesClassifier(t *testing.T) {
	t.Parallel()
	repo := &fakeRepository{}
	svc := New(repo, fixedClassifier{domain.CategoryFood}, 100)
	category := domain.CategoryDocuments
	item, err := svc.Add(context.Background(), -10, "Паспорт", &category, domain.Author{})
	if err != nil {
		t.Fatal(err)
	}
	if item.Category != domain.CategoryDocuments {
		t.Fatalf("category = %q", item.Category)
	}
}

func TestValidation(t *testing.T) {
	t.Parallel()
	svc := New(&fakeRepository{}, fixedClassifier{}, 3)
	if _, err := svc.Add(context.Background(), 1, "   ", nil, domain.Author{}); !errors.Is(err, ErrEmptyText) {
		t.Fatalf("empty error = %v", err)
	}
	if _, err := svc.Add(context.Background(), 1, "длинно", nil, domain.Author{}); !errors.Is(err, ErrTextTooLong) {
		t.Fatalf("long error = %v", err)
	}
}

func TestChatScopeIsPassedToRepository(t *testing.T) {
	t.Parallel()
	repo := &fakeRepository{}
	svc := New(repo, fixedClassifier{}, 100)
	if _, err := svc.Edit(context.Background(), -777, 1, "text"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(context.Background(), -888, 1); err != nil {
		t.Fatal(err)
	}
	if repo.updatedChatID != -777 || repo.deletedChatID != -888 {
		t.Fatalf("chat scoping was lost: %#v", repo)
	}
}
