package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

type Entitlements struct {
	db *sql.DB
}

func NewEntitlements(db *sql.DB) *Entitlements {
	return &Entitlements{db: db}
}

// AddCredits increments the user's credit balance.
func (r *Entitlements) AddCredits(ctx context.Context, userID int64, amount int) error {
	if amount <= 0 {
		return fmt.Errorf("credits amount must be positive")
	}
	query := `
		INSERT INTO user_entitlements (user_id, credits, updated_at)
		VALUES ($1, $2, now())
		ON CONFLICT (user_id) DO UPDATE
		SET credits = user_entitlements.credits + $2,
		    updated_at = now()
	`
	_, err := r.db.ExecContext(ctx, query, userID, amount)
	if err != nil {
		return fmt.Errorf("failed to add credits: %w", err)
	}
	return nil
}

func (r *Entitlements) GrantProduct(ctx context.Context, userID int64, p Product) error {
	if p.Credits > 0 {
		if err := r.AddCredits(ctx, userID, p.Credits); err != nil {
			return err
		}
	}
	if p.EntitlementType == nil || *p.EntitlementType == "" {
		return nil
	}

	var expiresAt interface{}
	if p.DurationSeconds != nil && *p.DurationSeconds > 0 {
		expiresAt = time.Now().UTC().Add(time.Duration(*p.DurationSeconds) * time.Second)
	}
	metadata := p.Metadata
	if metadata == nil {
		metadata = json.RawMessage(`{}`)
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO entitlements (user_id, type, expires_at, metadata)
		VALUES ($1, $2, $3, $4)
	`, userID, *p.EntitlementType, expiresAt, metadata)
	if err != nil {
		return fmt.Errorf("grant entitlement: %w", err)
	}
	return nil
}

// GetCredits returns the user's current credit balance.
func (r *Entitlements) GetCredits(ctx context.Context, userID int64) (int, error) {
	query := `SELECT credits FROM user_entitlements WHERE user_id = $1`
	var credits int
	err := r.db.QueryRowContext(ctx, query, userID).Scan(&credits)
	if err != nil {
		if err == sql.ErrNoRows {
			return 0, nil
		}
		return 0, fmt.Errorf("failed to get credits: %w", err)
	}
	return credits, nil
}

func (r *Entitlements) HasActive(ctx context.Context, userID int64, entitlementType string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM entitlements
			WHERE user_id = $1
			  AND type = $2
			  AND (expires_at IS NULL OR expires_at > now())
		)
	`, userID, entitlementType).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check active entitlement: %w", err)
	}
	return exists, nil
}

type EntitlementSummary struct {
	Type      string          `json:"type"`
	ExpiresAt *time.Time      `json:"expires_at,omitempty"`
	Metadata  json.RawMessage `json:"metadata"`
	CreatedAt time.Time       `json:"created_at"`
}

func (r *Entitlements) ListActive(ctx context.Context, userID int64) ([]EntitlementSummary, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT type, expires_at, metadata, created_at
		FROM entitlements
		WHERE user_id = $1
		  AND (expires_at IS NULL OR expires_at > now())
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list active entitlements: %w", err)
	}
	defer rows.Close()

	var out []EntitlementSummary
	for rows.Next() {
		var e EntitlementSummary
		var expires sql.NullTime
		var metadata []byte
		if err := rows.Scan(&e.Type, &expires, &metadata, &e.CreatedAt); err != nil {
			return nil, err
		}
		if expires.Valid {
			t := expires.Time.UTC()
			e.ExpiresAt = &t
		}
		if len(metadata) == 0 {
			metadata = []byte(`{}`)
		}
		e.Metadata = json.RawMessage(metadata)
		e.CreatedAt = e.CreatedAt.UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}

// ConsumeCredit decrements the user's credit balance by 1 if > 0.
// Returns true if consumed, false if insufficient funds.
func (r *Entitlements) ConsumeCredit(ctx context.Context, userID int64) (bool, error) {
	query := `
		UPDATE user_entitlements
		SET credits = credits - 1,
		    updated_at = now()
		WHERE user_id = $1 AND credits > 0
		RETURNING credits
	`
	var newBalance int
	err := r.db.QueryRowContext(ctx, query, userID).Scan(&newBalance)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, fmt.Errorf("failed to consume credit: %w", err)
	}
	return true, nil
}
