package classifier

import (
	"testing"

	"stepan/internal/domain"
)

func TestRussianVacationClassifier(t *testing.T) {
	t.Parallel()
	classifier := NewRussianVacation()
	tests := []struct {
		name string
		text string
		want domain.Category
	}{
		{"food", "Купить сок и воду", domain.CategoryFood},
		{"documents priority", "Положить билет на поезд", domain.CategoryDocuments},
		{"transport", "Заказать трансфер", domain.CategoryTransport},
		{"accommodation", "Проверить бронь отеля", domain.CategoryAccommodation},
		{"money", "Обменять евро", domain.CategoryMoney},
		{"packing", "Не забыть зарядку", domain.CategoryPacking},
		{"activities", "Сходить в музей", domain.CategoryActivities},
		{"fallback", "Позвонить Саше", domain.CategoryOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := classifier.Classify(tt.text); got != tt.want {
				t.Fatalf("Classify(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}
