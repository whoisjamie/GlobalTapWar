package repo

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type Wars struct {
	db *sql.DB
}

type War struct {
	ID        int64
	Type      string
	Status    string
	StartsAt  time.Time
	EndsAt    time.Time
	CryptoKey string
}

func NewWars(db *sql.DB) *Wars {
	return &Wars{db: db}
}

// CreateWar creates a new war.
func (r *Wars) CreateWar(ctx context.Context, warType string, status string, startsAt time.Time, endsAt time.Time) (int64, error) {
	// Check if exists to avoid errors if caller didn't check,
	// though caller should usually use GetWarByStartAt first.
	// We'll rely on the caller or the DB constraint (if we added it, but let's be safe).
	_, found, err := r.GetWarByStartAt(ctx, startsAt)
	if err != nil {
		return 0, err
	}
	if found {
		return 0, fmt.Errorf("war already exists at %v", startsAt)
	}

	query := `
		INSERT INTO wars (type, status, starts_at, ends_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT DO NOTHING
		RETURNING id
	`
	var id int64
	err = r.db.QueryRowContext(ctx, query, warType, status, startsAt, endsAt).Scan(&id)
	if err != nil {
		if err == sql.ErrNoRows {
			existing, found, getErr := r.GetWarByStartAt(ctx, startsAt)
			if getErr != nil {
				return 0, getErr
			}
			if found {
				return existing.ID, nil
			}
		}
		return 0, fmt.Errorf("create war error: %w", err)
	}
	return id, nil
}

// GetLatestScheduledOrActiveGlobalWar finds the earliest upcoming or active global war.
// This is somewhat ambiguous if we have multiple.
// "Earliest upcoming or active": Active matches first, then Scheduled.
// Ordered by starts_at ASC.
func (r *Wars) GetLatestScheduledOrActiveGlobalWar(ctx context.Context) (*War, bool, error) {
	query := `
		SELECT id, type, status, starts_at, ends_at
		FROM wars
		WHERE type='global' 
		  AND status IN ('scheduled', 'active')
		  AND ends_at > (now() - interval '5 minutes')
		ORDER BY starts_at ASC
		LIMIT 1
	`

	row := r.db.QueryRowContext(ctx, query)
	var w War
	err := row.Scan(&w.ID, &w.Type, &w.Status, &w.StartsAt, &w.EndsAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("get latest war error: %w", err)
	}

	w.StartsAt = w.StartsAt.UTC()
	w.EndsAt = w.EndsAt.UTC()

	return &w, true, nil
}

// GetWarByID fetches a war by ID.
func (r *Wars) GetWarByID(ctx context.Context, warID int64) (*War, bool, error) {
	query := `SELECT id, type, status, starts_at, ends_at FROM wars WHERE id = $1`
	var w War
	err := r.db.QueryRowContext(ctx, query, warID).Scan(&w.ID, &w.Type, &w.Status, &w.StartsAt, &w.EndsAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("get war by id error: %w", err)
	}
	w.StartsAt = w.StartsAt.UTC()
	w.EndsAt = w.EndsAt.UTC()
	return &w, true, nil
}

// GetWarByStartAt fetches a war by its start time (and type global).
func (r *Wars) GetWarByStartAt(ctx context.Context, startAt time.Time) (*War, bool, error) {
	query := `SELECT id, type, status, starts_at, ends_at FROM wars WHERE starts_at = $1 AND type = 'global'`
	var w War
	err := r.db.QueryRowContext(ctx, query, startAt).Scan(&w.ID, &w.Type, &w.Status, &w.StartsAt, &w.EndsAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("get war by start_at error: %w", err)
	}
	w.StartsAt = w.StartsAt.UTC()
	w.EndsAt = w.EndsAt.UTC()
	return &w, true, nil
}

// UpdateWarStatus updates the status of a war.
func (r *Wars) UpdateWarStatus(ctx context.Context, warID int64, status string) error {
	query := `UPDATE wars SET status = $1 WHERE id = $2`
	_, err := r.db.ExecContext(ctx, query, status, warID)
	if err != nil {
		return fmt.Errorf("update war status error: %w", err)
	}
	return nil
}

// GetFutureWars returns upcoming wars to help find "next".
func (r *Wars) GetFutureWars(ctx context.Context, after time.Time, limit int) ([]*War, error) {
	query := `
		SELECT id, type, status, starts_at, ends_at
		FROM wars
		WHERE type='global' AND starts_at > $1
		ORDER BY starts_at ASC
		LIMIT $2
	`
	rows, err := r.db.QueryContext(ctx, query, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []*War
	for rows.Next() {
		var w War
		if err := rows.Scan(&w.ID, &w.Type, &w.Status, &w.StartsAt, &w.EndsAt); err != nil {
			return nil, err
		}
		w.StartsAt = w.StartsAt.UTC()
		w.EndsAt = w.EndsAt.UTC()
		result = append(result, &w)
	}
	return result, nil
}
