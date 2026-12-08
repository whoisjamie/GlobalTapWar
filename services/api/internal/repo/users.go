package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type User struct {
	ID              int64      `json:"user_id"`
	TelegramUserID  int64      `json:"telegram_user_id"`
	Username        string     `json:"username"`
	IsBanned        bool       `json:"is_banned"` // Global hard ban
	SuspicionScore  int        `json:"suspicion_score"`
	IsShadowBanned  bool       `json:"is_shadow_banned"` // Shadow ban
	ShadowBanReason *string    `json:"shadow_ban_reason,omitempty"`
	ShadowBanUntil  *time.Time `json:"shadow_ban_until,omitempty"`
	FirstSeenAt     time.Time  `json:"first_seen_at"`
	LastSeenAt      time.Time  `json:"last_seen_at"`
}

type Users struct {
	db *sql.DB
}

func NewUsers(db *sql.DB) *Users {
	return &Users{db: db}
}

// UpsertByTelegramID inserts a user if they don't exist, or updates their username and last_seen if they do.
// Returns the internal database ID.
func (u *Users) UpsertByTelegramID(ctx context.Context, telegramUserID int64, username string) (int64, error) {
	// We use ON CONFLICT to handle upsert.
	// We always update last_seen_at.
	// We update username if it's provided (not empty).
	// Note: username in DB is nullable.

	query := `
		INSERT INTO users (telegram_user_id, username, first_seen_at, last_seen_at)
		VALUES ($1, $2, now(), now())
		ON CONFLICT (telegram_user_id) DO UPDATE
		SET last_seen_at = now(),
		    username = CASE WHEN $2 <> '' THEN $2 ELSE users.username END
		RETURNING id
	`

	var id int64
	// Use NullString for username if we wanted to be very precise about NULLs, but empty string vs null:
	// If input username is "", we pass "", handled by CASE above.
	// Actually, if input username is "", we might prefer to keep existing.

	err := u.db.QueryRowContext(ctx, query, telegramUserID, username).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("failed to upsert user: %w", err)
	}

	return id, nil
}

// GetByID fetches a user by their internal database ID.
func (u *Users) GetByID(ctx context.Context, id int64) (*User, bool, error) {
	query := `
		SELECT id, telegram_user_id, COALESCE(username, ''), is_banned, suspicion_score,
		       is_shadow_banned, shadow_ban_reason, shadow_ban_until, first_seen_at, last_seen_at
		FROM users
		WHERE id = $1
	`
	var user User
	var shadowReason sql.NullString
	var shadowUntil sql.NullTime
	err := u.db.QueryRowContext(ctx, query, id).Scan(
		&user.ID,
		&user.TelegramUserID,
		&user.Username,
		&user.IsBanned,
		&user.SuspicionScore,
		&user.IsShadowBanned,
		&shadowReason,
		&shadowUntil,
		&user.FirstSeenAt,
		&user.LastSeenAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("failed to get user by id: %w", err)
	}
	// Ensure UTC
	user.FirstSeenAt = user.FirstSeenAt.UTC()
	user.LastSeenAt = user.LastSeenAt.UTC()
	if shadowReason.Valid {
		user.ShadowBanReason = &shadowReason.String
	}
	if shadowUntil.Valid {
		t := shadowUntil.Time.UTC()
		user.ShadowBanUntil = &t
		if time.Now().UTC().After(t) {
			user.IsShadowBanned = false
		}
	}

	return &user, true, nil
}

// IncrementSuspicionScore atomically increases a user's suspicion score.
func (u *Users) IncrementSuspicionScore(ctx context.Context, userID int64, delta int) error {
	query := `
		UPDATE users
		SET suspicion_score = suspicion_score + $1
		WHERE id = $2
	`
	_, err := u.db.ExecContext(ctx, query, delta, userID)
	if err != nil {
		return fmt.Errorf("failed to increment suspicion score: %w", err)
	}
	return nil
}

// UpdateShadowBan sets the shadow ban status for a user.
func (u *Users) UpdateShadowBan(ctx context.Context, userID int64, isBanned bool, reason string, until *time.Time) error {
	query := `
		UPDATE users
		SET is_shadow_banned = $1,
		    shadow_ban_reason = $2,
		    shadow_ban_until = $3
		WHERE id = $4
	`
	_, err := u.db.ExecContext(ctx, query, isBanned, reason, until, userID)
	if err != nil {
		return fmt.Errorf("failed to update shadow ban: %w", err)
	}
	return nil
}

// GetSuspicionProfile fetches suspicion-related fields.
func (u *Users) GetSuspicionProfile(ctx context.Context, userID int64) (*User, error) {
	query := `
		SELECT id, is_banned, suspicion_score, is_shadow_banned, shadow_ban_until
		FROM users
		WHERE id = $1
	`
	var user User
	var shadowUntil sql.NullTime
	err := u.db.QueryRowContext(ctx, query, userID).Scan(&user.ID, &user.IsBanned, &user.SuspicionScore, &user.IsShadowBanned, &shadowUntil)
	if err != nil {
		return nil, err
	}
	if shadowUntil.Valid {
		t := shadowUntil.Time.UTC()
		user.ShadowBanUntil = &t
		if time.Now().UTC().After(t) {
			user.IsShadowBanned = false
		}
	}
	return &user, nil
}
