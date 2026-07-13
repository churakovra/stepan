package classifier

import (
	"strings"
	"unicode"

	"stepan/internal/domain"
)

type rule struct {
	category domain.Category
	words    []string
}

type Classifier struct {
	rules []rule
}

func NewRussianVacation() *Classifier {
	return &Classifier{rules: []rule{
		{domain.CategoryDocuments, []string{"паспорт", "виза", "страхов", "билет", "документ", "справк"}},
		{domain.CategoryTransport, []string{"такси", "автобус", "поезд", "самолет", "самолёт", "метро", "трансфер", "арендовать авто", "машин"}},
		{domain.CategoryAccommodation, []string{"отел", "гостиниц", "хостел", "апартамент", "квартир", "жиль", "заселение", "бронь"}},
		{domain.CategoryMoney, []string{"деньги", "валют", "карта", "налич", "бюджет", "обмен", "евро", "доллар", "бабк", "ден", "ман"}},
		{domain.CategoryFood, []string{"еда", "напит", "вода", "сок", "кофе", "чай", "перекус", "продукт", "ресторан", "водк", "пив", "бух", "алкаш", "сидр", "конья"}},
		{domain.CategoryPacking, []string{"одеж", "обув", "заряд", "чемодан", "рюкзак", "аптечк", "крем", "полотен", "купальник"}},
		{domain.CategoryActivities, []string{"музей", "экскурс", "пляж", "концерт", "парк", "развлеч", "поход", "билет в"}},
	}}
}

func (c *Classifier) Classify(text string) domain.Category {
	normalized := normalize(text)
	for _, rule := range c.rules {
		for _, word := range rule.words {
			if strings.Contains(normalized, word) {
				return rule.category
			}
		}
	}
	return domain.CategoryOther
}

func normalize(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	return strings.Join(strings.FieldsFunc(value, func(r rune) bool {
		return unicode.IsPunct(r) || unicode.IsSpace(r)
	}), " ")
}
