package repo

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type WarSession struct {
	ID                  int64      `json:"id"`
	WarID               int64      `json:"war_id"`
	UserID              int64      `json:"user_id"`
	SessionToken        string     `json:"session_id"`
	EntryType           string     `json:"entry_type"`
	GroupID             *int64     `json:"group_id,omitempty"`
	TapTotal            int        `json:"tap_total"`
	LastSeq             int        `json:"last_seq"`
	LastClientElapsedMS int        `json:"last_client_elapsed_ms"`
	SuspiciousScore     int        `json:"suspicious_score"`
	FinalizedAt         *time.Time `json:"finalized_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type WarSessions struct {
	db *sql.DB
}

func NewWarSessions(db *sql.DB) *WarSessions {
	return &WarSessions{db: db}
}

func (r *WarSessions) Create(ctx context.Context, warID, userID int64, token, entryType string, groupID *int64) (*WarSession, error) {
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO war_sessions (war_id, user_id, session_token, entry_type, group_id, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (war_id, user_id) DO UPDATE
		SET group_id = COALESCE(war_sessions.group_id, EXCLUDED.group_id),
		    updated_at = now()
		RETURNING id, war_id, user_id, session_token, entry_type, group_id, tap_total, last_seq,
		          last_client_elapsed_ms, suspicious_score, finalized_at, created_at, updated_at
	`, warID, userID, token, entryType, groupID)
	return scanWarSession(row)
}

func (r *WarSessions) GetByToken(ctx context.Context, token string) (*WarSession, bool, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, war_id, user_id, session_token, entry_type, group_id, tap_total, last_seq,
		       last_client_elapsed_ms, suspicious_score, finalized_at, created_at, updated_at
		FROM war_sessions
		WHERE session_token = $1
	`, token)
	session, err := scanWarSession(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, err
	}
	return session, true, nil
}

func (r *WarSessions) GetByWarUser(ctx context.Context, warID, userID int64) (*WarSession, bool, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, war_id, user_id, session_token, entry_type, group_id, tap_total, last_seq,
		       last_client_elapsed_ms, suspicious_score, finalized_at, created_at, updated_at
		FROM war_sessions
		WHERE war_id = $1 AND user_id = $2
	`, warID, userID)
	session, err := scanWarSession(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, err
	}
	return session, true, nil
}

func (r *WarSessions) AttachGroupIfMissing(ctx context.Context, token string, groupID int64) (*WarSession, error) {
	row := r.db.QueryRowContext(ctx, `
		UPDATE war_sessions
		SET group_id = COALESCE(group_id, $2),
		    updated_at = now()
		WHERE session_token = $1
		RETURNING id, war_id, user_id, session_token, entry_type, group_id, tap_total, last_seq,
		          last_client_elapsed_ms, suspicious_score, finalized_at, created_at, updated_at
	`, token, groupID)
	session, err := scanWarSession(row)
	if err != nil {
		return nil, fmt.Errorf("attach group to war session: %w", err)
	}
	return session, nil
}

func (r *WarSessions) UpdateTapState(ctx context.Context, token string, tapTotal, lastSeq, elapsedMS, suspiciousScore int) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE war_sessions
		SET tap_total = $2,
		    last_seq = $3,
		    last_client_elapsed_ms = $4,
		    suspicious_score = suspicious_score + $5,
		    updated_at = now()
		WHERE session_token = $1
	`, token, tapTotal, lastSeq, elapsedMS, suspiciousScore)
	if err != nil {
		return fmt.Errorf("update war session taps: %w", err)
	}
	return nil
}

func (r *WarSessions) Finalize(ctx context.Context, token string, tapTotal int) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE war_sessions
		SET tap_total = $2,
		    finalized_at = COALESCE(finalized_at, now()),
		    updated_at = now()
		WHERE session_token = $1
	`, token, tapTotal)
	if err != nil {
		return fmt.Errorf("finalize war session: %w", err)
	}
	return nil
}

func scanWarSession(row interface {
	Scan(dest ...interface{}) error
}) (*WarSession, error) {
	var s WarSession
	var groupID sql.NullInt64
	var finalized sql.NullTime
	err := row.Scan(
		&s.ID,
		&s.WarID,
		&s.UserID,
		&s.SessionToken,
		&s.EntryType,
		&groupID,
		&s.TapTotal,
		&s.LastSeq,
		&s.LastClientElapsedMS,
		&s.SuspiciousScore,
		&finalized,
		&s.CreatedAt,
		&s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if groupID.Valid {
		v := groupID.Int64
		s.GroupID = &v
	}
	if finalized.Valid {
		t := finalized.Time.UTC()
		s.FinalizedAt = &t
	}
	s.CreatedAt = s.CreatedAt.UTC()
	s.UpdatedAt = s.UpdatedAt.UTC()
	return &s, nil
}
