package domain

import (
	"errors"
	"time"
)

var ErrNotFound = errors.New("item not found")

type Category string

const (
	CategoryFood          Category = "Еда и напитки"
	CategoryDocuments     Category = "Документы"
	CategoryTransport     Category = "Транспорт"
	CategoryAccommodation Category = "Жильё"
	CategoryActivities    Category = "Развлечения"
	CategoryPacking       Category = "Вещи"
	CategoryMoney         Category = "Деньги"
	CategoryOther         Category = "Другое"
)

var Categories = []Category{
	CategoryFood,
	CategoryDocuments,
	CategoryTransport,
	CategoryAccommodation,
	CategoryActivities,
	CategoryPacking,
	CategoryMoney,
	CategoryOther,
}

type Item struct {
	ID         int64
	ChatID     int64
	Text       string
	Category   Category
	AuthorID   int64
	AuthorName string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type Author struct {
	ID   int64
	Name string
}
