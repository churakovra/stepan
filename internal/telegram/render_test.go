package telegram

import (
	"strings"
	"testing"
	"unicode/utf8"

	"stepan/internal/domain"
)

func TestRenderListGroupsInStableOrder(t *testing.T) {
	t.Parallel()
	items := []domain.Item{
		{ID: 2, Text: "Паспорт", Category: domain.CategoryDocuments, AuthorName: "@masha"},
		{ID: 1, Text: "Сок", Category: domain.CategoryFood, AuthorName: "@ivan"},
	}
	got := strings.Join(renderList(items), "\n")
	if strings.Index(got, string(domain.CategoryFood)) > strings.Index(got, string(domain.CategoryDocuments)) {
		t.Fatalf("category order is unstable:\n%s", got)
	}
	for _, expected := range []string{"#1 · Сок — @ivan", "#2 · Паспорт — @masha"} {
		if !strings.Contains(got, expected) {
			t.Fatalf("missing %q in:\n%s", expected, got)
		}
	}
}

func TestRenderListRespectsTelegramLimit(t *testing.T) {
	t.Parallel()
	items := make([]domain.Item, 50)
	for i := range items {
		items[i] = domain.Item{ID: int64(i + 1), Text: strings.Repeat("я", 200), Category: domain.CategoryOther, AuthorName: "user"}
	}
	chunks := renderList(items)
	if len(chunks) < 2 {
		t.Fatal("expected multiple chunks")
	}
	for _, chunk := range chunks {
		if utf8.RuneCountInString(chunk) > maxTelegramMessage {
			t.Fatalf("chunk has %d runes", utf8.RuneCountInString(chunk))
		}
	}
}

func TestRenderPinnedListIsSingleMessage(t *testing.T) {
	t.Parallel()
	items := make([]domain.Item, 50)
	for i := range items {
		items[i] = domain.Item{ID: int64(i + 1), Text: strings.Repeat("я", 200), Category: domain.CategoryOther, AuthorName: "user"}
	}
	message := renderPinnedList(items)
	if utf8.RuneCountInString(message) > maxTelegramMessage {
		t.Fatalf("pinned message has %d runes", utf8.RuneCountInString(message))
	}
	if !strings.Contains(message, "Полный список: /list") {
		t.Fatalf("overflow notice missing: %q", message[len(message)-100:])
	}
}
