package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"
)

var ErrDuplicateEntry = errors.New("duplicate entry")

type WarEntries struct {
	db *sql.DB
}

func NewWarEntries(db *sql.DB) *WarEntries {
	return &WarEntries{db: db}
}

// CreateFreeEntry records a user joining a war.
// Returns ErrDuplicateEntry if already exists.
func (r *WarEntries) CreateFreeEntry(ctx context.Context, warID, userID int64) error {
	return r.CreateEntry(ctx, warID, userID, "free")
}

func (r *WarEntries) CreateEntry(ctx context.Context, warID, userID int64, entryType string) error {
	query := `
		INSERT INTO war_entries (war_id, user_id, entry_type) 
		VALUES ($1, $2, $3)
	`
	_, err := r.db.ExecContext(ctx, query, warID, userID, entryType)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return ErrDuplicateEntry
		}
		return fmt.Errorf("create free entry error: %w", err)
	}
	return nil
}

// CreatePaidEntry records a user joining a war with a paid credit.
func (r *WarEntries) CreatePaidEntry(ctx context.Context, warID, userID int64) error {
	return r.CreateEntry(ctx, warID, userID, "paid")
}
