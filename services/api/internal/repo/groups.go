package repo

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type TelegramGroup struct {
	ID             int64     `json:"id"`
	TelegramChatID int64     `json:"telegram_chat_id"`
	Title          string    `json:"title"`
	CreatedAt      time.Time `json:"created_at"`
	LastSeenAt     time.Time `json:"last_seen_at"`
}

type Groups struct {
	db *sql.DB
}

func NewGroups(db *sql.DB) *Groups {
	return &Groups{db: db}
}

func (r *Groups) UpsertByTelegramChatID(ctx context.Context, chatID int64, title string, registeredBy *int64) (*TelegramGroup, error) {
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO telegram_groups (telegram_chat_id, title, registered_by_user_id, last_seen_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (telegram_chat_id) DO UPDATE
		SET title = CASE WHEN $2 <> '' THEN $2 ELSE telegram_groups.title END,
		    last_seen_at = now()
		RETURNING id, telegram_chat_id, COALESCE(title, ''), created_at, last_seen_at
	`, chatID, title, registeredBy)

	var g TelegramGroup
	err := row.Scan(&g.ID, &g.TelegramChatID, &g.Title, &g.CreatedAt, &g.LastSeenAt)
	if err != nil {
		return nil, fmt.Errorf("upsert telegram group: %w", err)
	}
	g.CreatedAt = g.CreatedAt.UTC()
	g.LastSeenAt = g.LastSeenAt.UTC()
	return &g, nil
}

func (r *Groups) GetByTelegramChatID(ctx context.Context, chatID int64) (*TelegramGroup, bool, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, telegram_chat_id, COALESCE(title, ''), created_at, last_seen_at
		FROM telegram_groups
		WHERE telegram_chat_id = $1
	`, chatID)

	var g TelegramGroup
	err := row.Scan(&g.ID, &g.TelegramChatID, &g.Title, &g.CreatedAt, &g.LastSeenAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("get telegram group: %w", err)
	}
	g.CreatedAt = g.CreatedAt.UTC()
	g.LastSeenAt = g.LastSeenAt.UTC()
	return &g, true, nil
}

func (r *Groups) AddWarEntry(ctx context.Context, warID, groupID, userID int64) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO group_war_entries (war_id, group_id, user_id)
		VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING
	`, warID, groupID, userID)
	if err != nil {
		return fmt.Errorf("add group war entry: %w", err)
	}
	return nil
}
