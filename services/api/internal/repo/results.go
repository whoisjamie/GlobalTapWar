package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

var ErrDuplicateResult = errors.New("duplicate result")

type WarResults struct {
	db *sql.DB
}

type ResultSummary struct {
	WarID      int64     `json:"war_id"`
	Taps       int       `json:"taps"`
	Rank       int       `json:"rank"`
	Percentile *float64  `json:"percentile,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type UserStats struct {
	TotalWars   int     `json:"total_wars"`
	TotalTaps   int     `json:"total_taps"`
	BestRank    int     `json:"best_rank"`
	AverageTaps float64 `json:"average_taps"`
	LastWarTaps int     `json:"last_war_taps"`
	SeasonXP    int     `json:"season_xp"`
	StreakDays  int     `json:"streak_days"`
	Credits     int     `json:"credits"`
	RankTier    string  `json:"rank_tier"`
}

func NewWarResults(db *sql.DB) *WarResults {
	return &WarResults{db: db}
}

// CreateResult records a user's score for a war.
func (r *WarResults) CreateResult(ctx context.Context, warID, userID int64, taps int, rank int, percentile *float64, isValid bool, suspiciousScore int) error {
	query := `
		INSERT INTO war_results (war_id, user_id, taps, rank, percentile, is_valid, suspicious_score)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	// Assuming unique constraint on (war_id, user_id) exists in schema.
	_, err := r.db.ExecContext(ctx, query, warID, userID, taps, rank, percentile, isValid, suspiciousScore)
	if err != nil {
		// Detect duplicate key error (Postgres code 23505)
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return ErrDuplicateResult
		}
		return fmt.Errorf("create war result error: %w", err)
	}
	return nil
}

// ListRecentByUser fetches recent results for a user.
func (r *WarResults) ListRecentByUser(ctx context.Context, userID int64, limit int) ([]ResultSummary, error) {
	if limit < 1 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}

	// created_at is default now() in schema usually.
	query := `
		SELECT war_id, taps, COALESCE(rank, 0), percentile, created_at
		FROM war_results
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`
	rows, err := r.db.QueryContext(ctx, query, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("list recent results error: %w", err)
	}
	defer rows.Close()

	var results []ResultSummary
	for rows.Next() {
		var s ResultSummary
		var percentile sql.NullFloat64
		if err := rows.Scan(&s.WarID, &s.Taps, &s.Rank, &percentile, &s.CreatedAt); err != nil {
			return nil, err
		}
		s.CreatedAt = s.CreatedAt.UTC()
		if percentile.Valid {
			v := percentile.Float64
			s.Percentile = &v
		}
		results = append(results, s)
	}
	return results, nil
}

func (r *WarResults) GetUserStats(ctx context.Context, userID int64, credits int, xp int, streakDays int) (*UserStats, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT
			COUNT(*)::int,
			COALESCE(SUM(taps), 0)::int,
			COALESCE(MIN(NULLIF(rank, 0)), 0)::int,
			COALESCE(AVG(taps), 0)::float8,
			COALESCE((ARRAY_AGG(taps ORDER BY created_at DESC))[1], 0)::int
		FROM war_results
		WHERE user_id = $1 AND is_valid = true
	`, userID)

	stats := &UserStats{
		Credits:    credits,
		SeasonXP:   xp,
		StreakDays: streakDays,
		RankTier:   rankTierForXP(xp),
	}
	if err := row.Scan(&stats.TotalWars, &stats.TotalTaps, &stats.BestRank, &stats.AverageTaps, &stats.LastWarTaps); err != nil {
		return nil, fmt.Errorf("get user stats: %w", err)
	}
	return stats, nil
}

func (r *WarResults) AddRewardXP(ctx context.Context, userID int64, taps int) error {
	xp := taps
	if xp < 1 {
		xp = 1
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_reward_state (user_id, xp, updated_at)
		VALUES ($1, $2, now())
		ON CONFLICT (user_id) DO UPDATE
		SET xp = user_reward_state.xp + $2,
		    updated_at = now()
	`, userID, xp)
	if err != nil {
		return fmt.Errorf("add reward xp: %w", err)
	}
	return nil
}

func (r *WarResults) GetRewardState(ctx context.Context, userID int64) (int, int, error) {
	var xp, streak int
	err := r.db.QueryRowContext(ctx, `
		SELECT xp, streak_days
		FROM user_reward_state
		WHERE user_id = $1
	`, userID).Scan(&xp, &streak)
	if err != nil {
		if err == sql.ErrNoRows {
			return 0, 0, nil
		}
		return 0, 0, fmt.Errorf("get reward state: %w", err)
	}
	return xp, streak, nil
}

func rankTierForXP(xp int) string {
	switch {
	case xp >= 10000:
		return "Mythic"
	case xp >= 5000:
		return "Diamond"
	case xp >= 2000:
		return "Platinum"
	case xp >= 800:
		return "Gold"
	case xp >= 250:
		return "Silver"
	default:
		return "Bronze"
	}
}
