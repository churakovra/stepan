package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stepan/internal/domain"
)

type Repository struct {
	pool    *pgxpool.Pool
	timeout time.Duration
}

func New(pool *pgxpool.Pool, timeout time.Duration) *Repository {
	return &Repository{pool: pool, timeout: timeout}
}

func (r *Repository) Create(ctx context.Context, chatID int64, text string, category domain.Category, author domain.Author) (domain.Item, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	const query = `
		INSERT INTO items (chat_id, text, category, author_id, author_name)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, chat_id, text, category, author_id, author_name, created_at, updated_at`
	item, err := scanItem(r.pool.QueryRow(ctx, query, chatID, text, category, author.ID, author.Name))
	if err != nil {
		return domain.Item{}, fmt.Errorf("create item: %w", err)
	}
	return item, nil
}

func (r *Repository) List(ctx context.Context, chatID int64) ([]domain.Item, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	const query = `
		SELECT id, chat_id, text, category, author_id, author_name, created_at, updated_at
		FROM items WHERE chat_id = $1 ORDER BY created_at, id`
	rows, err := r.pool.Query(ctx, query, chatID)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Item, 0)
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, fmt.Errorf("scan item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate items: %w", err)
	}
	return items, nil
}

func (r *Repository) UpdateText(ctx context.Context, chatID, id int64, text string) (domain.Item, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	const query = `
		UPDATE items SET text = $3, updated_at = now()
		WHERE chat_id = $1 AND id = $2
		RETURNING id, chat_id, text, category, author_id, author_name, created_at, updated_at`
	item, err := scanItem(r.pool.QueryRow(ctx, query, chatID, id, text))
	if err := translateNotFound(err); err != nil {
		return domain.Item{}, fmt.Errorf("update item text: %w", err)
	}
	return item, nil
}

func (r *Repository) Move(ctx context.Context, chatID, id int64, category domain.Category) (domain.Item, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	const query = `
		UPDATE items SET category = $3, updated_at = now()
		WHERE chat_id = $1 AND id = $2
		RETURNING id, chat_id, text, category, author_id, author_name, created_at, updated_at`
	item, err := scanItem(r.pool.QueryRow(ctx, query, chatID, id, category))
	if err := translateNotFound(err); err != nil {
		return domain.Item{}, fmt.Errorf("move item: %w", err)
	}
	return item, nil
}

func (r *Repository) Delete(ctx context.Context, chatID, id int64) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	command, err := r.pool.Exec(ctx, `DELETE FROM items WHERE chat_id = $1 AND id = $2`, chatID, id)
	if err != nil {
		return fmt.Errorf("delete item: %w", err)
	}
	if command.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Repository) PinnedMessageID(ctx context.Context, chatID int64) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	var messageID int
	err := r.pool.QueryRow(ctx, `SELECT pinned_message_id FROM chat_settings WHERE chat_id = $1`, chatID).Scan(&messageID)
	if err := translateNotFound(err); err != nil {
		return 0, fmt.Errorf("get pinned message ID: %w", err)
	}
	return messageID, nil
}

func (r *Repository) SetPinnedMessageID(ctx context.Context, chatID int64, messageID int) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	_, err := r.pool.Exec(ctx, `
		INSERT INTO chat_settings (chat_id, pinned_message_id)
		VALUES ($1, $2)
		ON CONFLICT (chat_id) DO UPDATE
		SET pinned_message_id = EXCLUDED.pinned_message_id, updated_at = now()`, chatID, messageID)
	if err != nil {
		return fmt.Errorf("set pinned message ID: %w", err)
	}
	return nil
}

func (r *Repository) ClearPinnedMessageID(ctx context.Context, chatID int64) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	_, err := r.pool.Exec(ctx, `DELETE FROM chat_settings WHERE chat_id = $1`, chatID)
	if err != nil {
		return fmt.Errorf("clear pinned message ID: %w", err)
	}
	return nil
}

type scanner interface {
	Scan(...any) error
}

func scanItem(row scanner) (domain.Item, error) {
	var item domain.Item
	err := row.Scan(&item.ID, &item.ChatID, &item.Text, &item.Category, &item.AuthorID, &item.AuthorName, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func translateNotFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return err
}
