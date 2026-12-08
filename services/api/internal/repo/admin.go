package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

type AdminOverview struct {
	Users        int `json:"users"`
	ActiveWars   int `json:"active_wars"`
	EndedWars    int `json:"ended_wars"`
	ValidResults int `json:"valid_results"`
	PaymentsPaid int `json:"payments_paid"`
	RevenueXTR   int `json:"revenue_xtr"`
	ActiveGroups int `json:"active_groups"`
	ShadowBanned int `json:"shadow_banned"`
}

type AdminUserSummary struct {
	ID              int64      `json:"id"`
	TelegramUserID  int64      `json:"telegram_user_id"`
	Username        string     `json:"username"`
	IsBanned        bool       `json:"is_banned"`
	SuspicionScore  int        `json:"suspicion_score"`
	IsShadowBanned  bool       `json:"is_shadow_banned"`
	ShadowBanReason *string    `json:"shadow_ban_reason,omitempty"`
	ShadowBanUntil  *time.Time `json:"shadow_ban_until,omitempty"`
	Credits         int        `json:"credits"`
	TotalWars       int        `json:"total_wars"`
	TotalTaps       int        `json:"total_taps"`
	FirstSeenAt     time.Time  `json:"first_seen_at"`
	LastSeenAt      time.Time  `json:"last_seen_at"`
}

type AdminGroupSummary struct {
	ID             int64     `json:"id"`
	TelegramChatID int64     `json:"telegram_chat_id"`
	Title          string    `json:"title"`
	Members        int       `json:"members"`
	CreatedAt      time.Time `json:"created_at"`
	LastSeenAt     time.Time `json:"last_seen_at"`
}

type AdminSeason struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	StartsAt  time.Time `json:"starts_at"`
	EndsAt    time.Time `json:"ends_at"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type AdminAuditLog struct {
	ID          int64           `json:"id"`
	AdminUserID *int64          `json:"admin_user_id,omitempty"`
	Action      string          `json:"action"`
	TargetType  string          `json:"target_type"`
	TargetID    string          `json:"target_id"`
	Metadata    json.RawMessage `json:"metadata"`
	CreatedAt   time.Time       `json:"created_at"`
}

type AdminDailyMetric struct {
	Day        string `json:"day"`
	NewUsers   int    `json:"new_users"`
	Results    int    `json:"results"`
	Payments   int    `json:"payments"`
	RevenueXTR int    `json:"revenue_xtr"`
}

type AdminPaymentMetric struct {
	SKU        string `json:"sku"`
	Orders     int    `json:"orders"`
	RevenueXTR int    `json:"revenue_xtr"`
}

type AdminWarMetric struct {
	WarID        int64   `json:"war_id"`
	Players      int     `json:"players"`
	BestTaps     int     `json:"best_taps"`
	AverageTaps  float64 `json:"average_taps"`
	ValidResults int     `json:"valid_results"`
}

type AdminMetrics struct {
	GeneratedAt time.Time            `json:"generated_at"`
	Daily       []AdminDailyMetric   `json:"daily"`
	BySKU       []AdminPaymentMetric `json:"by_sku"`
	TopWars     []AdminWarMetric     `json:"top_wars"`
}

type AdminRepo struct {
	db *sql.DB
}

func NewAdminRepo(db *sql.DB) *AdminRepo {
	return &AdminRepo{db: db}
}

func (r *AdminRepo) Overview(ctx context.Context) (*AdminOverview, error) {
	var o AdminOverview
	err := r.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*)::int FROM users),
			(SELECT COUNT(*)::int FROM wars WHERE status = 'active'),
			(SELECT COUNT(*)::int FROM wars WHERE status = 'ended'),
			(SELECT COUNT(*)::int FROM war_results WHERE is_valid = true),
			(SELECT COUNT(*)::int FROM payments WHERE status = 'paid'),
			(SELECT COALESCE(SUM(amount), 0)::int FROM payments WHERE status = 'paid' AND currency = 'XTR'),
			(SELECT COUNT(*)::int FROM telegram_groups),
			(SELECT COUNT(*)::int FROM users WHERE is_shadow_banned = true AND (shadow_ban_until IS NULL OR shadow_ban_until > now()))
	`).Scan(&o.Users, &o.ActiveWars, &o.EndedWars, &o.ValidResults, &o.PaymentsPaid, &o.RevenueXTR, &o.ActiveGroups, &o.ShadowBanned)
	if err != nil {
		return nil, fmt.Errorf("admin overview: %w", err)
	}
	return &o, nil
}

func (r *AdminRepo) Audit(ctx context.Context, adminUserID int64, action, targetType, targetID string) error {
	return r.AuditWithMetadata(ctx, adminUserID, action, targetType, targetID, nil)
}

func (r *AdminRepo) AuditWithMetadata(ctx context.Context, adminUserID int64, action, targetType, targetID string, metadata json.RawMessage) error {
	if metadata == nil {
		metadata = json.RawMessage(`{}`)
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO admin_audit_logs (admin_user_id, action, target_type, target_id, metadata)
		VALUES ($1, $2, $3, $4, $5)
	`, adminUserID, action, targetType, targetID, metadata)
	if err != nil {
		return fmt.Errorf("admin audit: %w", err)
	}
	return nil
}

func (r *AdminRepo) ListUsers(ctx context.Context, query string, limit int) ([]AdminUserSummary, error) {
	limit = clampLimit(limit, 25, 200)
	rows, err := r.db.QueryContext(ctx, `
		WITH result_stats AS (
			SELECT user_id, COUNT(*)::int AS total_wars, COALESCE(SUM(taps), 0)::int AS total_taps
			FROM war_results
			GROUP BY user_id
		)
		SELECT u.id, u.telegram_user_id, COALESCE(u.username, ''), u.is_banned, u.suspicion_score,
		       u.is_shadow_banned, u.shadow_ban_reason, u.shadow_ban_until,
		       COALESCE(ue.credits, 0)::int,
		       COALESCE(rs.total_wars, 0)::int,
		       COALESCE(rs.total_taps, 0)::int,
		       u.first_seen_at, u.last_seen_at
		FROM users u
		LEFT JOIN user_entitlements ue ON ue.user_id = u.id
		LEFT JOIN result_stats rs ON rs.user_id = u.id
		WHERE $1 = ''
		   OR lower(COALESCE(u.username, '')) LIKE '%' || lower($1) || '%'
		   OR u.telegram_user_id::text = $1
		   OR u.id::text = $1
		ORDER BY u.last_seen_at DESC
		LIMIT $2
	`, query, limit)
	if err != nil {
		return nil, fmt.Errorf("list admin users: %w", err)
	}
	defer rows.Close()

	users := []AdminUserSummary{}
	for rows.Next() {
		var u AdminUserSummary
		var reason sql.NullString
		var until sql.NullTime
		if err := rows.Scan(
			&u.ID,
			&u.TelegramUserID,
			&u.Username,
			&u.IsBanned,
			&u.SuspicionScore,
			&u.IsShadowBanned,
			&reason,
			&until,
			&u.Credits,
			&u.TotalWars,
			&u.TotalTaps,
			&u.FirstSeenAt,
			&u.LastSeenAt,
		); err != nil {
			return nil, err
		}
		if reason.Valid {
			u.ShadowBanReason = &reason.String
		}
		if until.Valid {
			t := until.Time.UTC()
			u.ShadowBanUntil = &t
			if time.Now().UTC().After(t) {
				u.IsShadowBanned = false
			}
		}
		u.FirstSeenAt = u.FirstSeenAt.UTC()
		u.LastSeenAt = u.LastSeenAt.UTC()
		users = append(users, u)
	}
	return users, rows.Err()
}

func (r *AdminRepo) SetUserModeration(ctx context.Context, adminUserID, userID int64, isBanned, isShadowBanned bool, reason string, shadowBanUntil *time.Time) error {
	metadata, _ := json.Marshal(map[string]interface{}{
		"is_banned":          isBanned,
		"is_shadow_banned":   isShadowBanned,
		"reason":             reason,
		"shadow_ban_until":   shadowBanUntil,
		"target_internal_id": userID,
	})
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin moderation tx: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		UPDATE users
		SET is_banned = $2,
		    is_shadow_banned = $3,
		    shadow_ban_reason = CASE WHEN $3 THEN NULLIF($4, '') ELSE NULL END,
		    shadow_ban_until = CASE WHEN $3 THEN $5 ELSE NULL END
		WHERE id = $1
	`, userID, isBanned, isShadowBanned, reason, shadowBanUntil)
	if err != nil {
		return fmt.Errorf("update user moderation: %w", err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO admin_audit_logs (admin_user_id, action, target_type, target_id, metadata)
		VALUES ($1, 'user_moderation_update', 'user', $2, $3)
	`, adminUserID, fmt.Sprintf("%d", userID), json.RawMessage(metadata)); err != nil {
		return fmt.Errorf("audit user moderation: %w", err)
	}
	return tx.Commit()
}

func (r *AdminRepo) ListGroups(ctx context.Context, limit int) ([]AdminGroupSummary, error) {
	limit = clampLimit(limit, 25, 200)
	rows, err := r.db.QueryContext(ctx, `
		SELECT g.id, g.telegram_chat_id, COALESCE(g.title, ''),
		       COUNT(DISTINCT gwe.user_id)::int AS members,
		       g.created_at, g.last_seen_at
		FROM telegram_groups g
		LEFT JOIN group_war_entries gwe ON gwe.group_id = g.id
		GROUP BY g.id
		ORDER BY g.last_seen_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}
	defer rows.Close()

	groups := []AdminGroupSummary{}
	for rows.Next() {
		var g AdminGroupSummary
		if err := rows.Scan(&g.ID, &g.TelegramChatID, &g.Title, &g.Members, &g.CreatedAt, &g.LastSeenAt); err != nil {
			return nil, err
		}
		g.CreatedAt = g.CreatedAt.UTC()
		g.LastSeenAt = g.LastSeenAt.UTC()
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

func (r *AdminRepo) ListSeasons(ctx context.Context, limit int) ([]AdminSeason, error) {
	limit = clampLimit(limit, 10, 100)
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, starts_at, ends_at, status, created_at
		FROM seasons
		ORDER BY starts_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list seasons: %w", err)
	}
	defer rows.Close()

	seasons := []AdminSeason{}
	for rows.Next() {
		var s AdminSeason
		if err := rows.Scan(&s.ID, &s.Name, &s.StartsAt, &s.EndsAt, &s.Status, &s.CreatedAt); err != nil {
			return nil, err
		}
		s.StartsAt = s.StartsAt.UTC()
		s.EndsAt = s.EndsAt.UTC()
		s.CreatedAt = s.CreatedAt.UTC()
		seasons = append(seasons, s)
	}
	return seasons, rows.Err()
}

func (r *AdminRepo) UpsertSeason(ctx context.Context, adminUserID int64, s AdminSeason) (*AdminSeason, error) {
	metadata, _ := json.Marshal(map[string]interface{}{
		"id":        s.ID,
		"name":      s.Name,
		"starts_at": s.StartsAt,
		"ends_at":   s.EndsAt,
		"status":    s.Status,
	})
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin season tx: %w", err)
	}
	defer tx.Rollback()

	var row *sql.Row
	if s.ID > 0 {
		row = tx.QueryRowContext(ctx, `
			UPDATE seasons
			SET name = $2, starts_at = $3, ends_at = $4, status = $5
			WHERE id = $1
			RETURNING id, name, starts_at, ends_at, status, created_at
		`, s.ID, s.Name, s.StartsAt, s.EndsAt, s.Status)
	} else {
		row = tx.QueryRowContext(ctx, `
			INSERT INTO seasons (name, starts_at, ends_at, status)
			VALUES ($1, $2, $3, $4)
			RETURNING id, name, starts_at, ends_at, status, created_at
		`, s.Name, s.StartsAt, s.EndsAt, s.Status)
	}

	var saved AdminSeason
	if err := row.Scan(&saved.ID, &saved.Name, &saved.StartsAt, &saved.EndsAt, &saved.Status, &saved.CreatedAt); err != nil {
		return nil, fmt.Errorf("upsert season: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO admin_audit_logs (admin_user_id, action, target_type, target_id, metadata)
		VALUES ($1, 'season_upsert', 'season', $2, $3)
	`, adminUserID, fmt.Sprintf("%d", saved.ID), json.RawMessage(metadata)); err != nil {
		return nil, fmt.Errorf("audit season upsert: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	saved.StartsAt = saved.StartsAt.UTC()
	saved.EndsAt = saved.EndsAt.UTC()
	saved.CreatedAt = saved.CreatedAt.UTC()
	return &saved, nil
}

func (r *AdminRepo) Metrics(ctx context.Context) (*AdminMetrics, error) {
	metrics := &AdminMetrics{GeneratedAt: time.Now().UTC()}
	dailyRows, err := r.db.QueryContext(ctx, `
		WITH days AS (
			SELECT generate_series((now()::date - interval '13 days')::date, now()::date, interval '1 day')::date AS day
		),
		users_by_day AS (
			SELECT first_seen_at::date AS day, COUNT(*)::int AS count FROM users GROUP BY first_seen_at::date
		),
		results_by_day AS (
			SELECT created_at::date AS day, COUNT(*)::int AS count FROM war_results GROUP BY created_at::date
		),
		payments_by_day AS (
			SELECT created_at::date AS day, COUNT(*)::int AS count, COALESCE(SUM(amount), 0)::int AS revenue
			FROM payments
			WHERE status = 'paid' AND currency = 'XTR'
			GROUP BY created_at::date
		)
		SELECT d.day::text,
		       COALESCE(u.count, 0),
		       COALESCE(r.count, 0),
		       COALESCE(p.count, 0),
		       COALESCE(p.revenue, 0)
		FROM days d
		LEFT JOIN users_by_day u ON u.day = d.day
		LEFT JOIN results_by_day r ON r.day = d.day
		LEFT JOIN payments_by_day p ON p.day = d.day
		ORDER BY d.day ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("daily metrics: %w", err)
	}
	for dailyRows.Next() {
		var d AdminDailyMetric
		if err := dailyRows.Scan(&d.Day, &d.NewUsers, &d.Results, &d.Payments, &d.RevenueXTR); err != nil {
			dailyRows.Close()
			return nil, err
		}
		metrics.Daily = append(metrics.Daily, d)
	}
	if err := dailyRows.Close(); err != nil {
		return nil, err
	}

	skuRows, err := r.db.QueryContext(ctx, `
		SELECT COALESCE(NULLIF(sku, ''), 'unknown'), COUNT(*)::int, COALESCE(SUM(amount), 0)::int
		FROM payments
		WHERE status = 'paid' AND currency = 'XTR'
		GROUP BY COALESCE(NULLIF(sku, ''), 'unknown')
		ORDER BY 3 DESC, 2 DESC
		LIMIT 20
	`)
	if err != nil {
		return nil, fmt.Errorf("sku metrics: %w", err)
	}
	for skuRows.Next() {
		var m AdminPaymentMetric
		if err := skuRows.Scan(&m.SKU, &m.Orders, &m.RevenueXTR); err != nil {
			skuRows.Close()
			return nil, err
		}
		metrics.BySKU = append(metrics.BySKU, m)
	}
	if err := skuRows.Close(); err != nil {
		return nil, err
	}

	warRows, err := r.db.QueryContext(ctx, `
		SELECT war_id, COUNT(*)::int, COALESCE(MAX(taps), 0)::int, COALESCE(AVG(taps), 0)::float8,
		       COUNT(*) FILTER (WHERE is_valid = true)::int
		FROM war_results
		GROUP BY war_id
		ORDER BY COUNT(*) DESC, MAX(taps) DESC
		LIMIT 20
	`)
	if err != nil {
		return nil, fmt.Errorf("war metrics: %w", err)
	}
	for warRows.Next() {
		var m AdminWarMetric
		if err := warRows.Scan(&m.WarID, &m.Players, &m.BestTaps, &m.AverageTaps, &m.ValidResults); err != nil {
			warRows.Close()
			return nil, err
		}
		metrics.TopWars = append(metrics.TopWars, m)
	}
	if err := warRows.Close(); err != nil {
		return nil, err
	}
	return metrics, nil
}

func (r *AdminRepo) ListAuditLogs(ctx context.Context, limit int) ([]AdminAuditLog, error) {
	limit = clampLimit(limit, 50, 200)
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, admin_user_id, action, target_type, COALESCE(target_id, ''), metadata, created_at
		FROM admin_audit_logs
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list audit logs: %w", err)
	}
	defer rows.Close()

	logs := []AdminAuditLog{}
	for rows.Next() {
		var l AdminAuditLog
		var adminID sql.NullInt64
		var metadata []byte
		if err := rows.Scan(&l.ID, &adminID, &l.Action, &l.TargetType, &l.TargetID, &metadata, &l.CreatedAt); err != nil {
			return nil, err
		}
		if adminID.Valid {
			v := adminID.Int64
			l.AdminUserID = &v
		}
		if len(metadata) == 0 {
			metadata = []byte(`{}`)
		}
		l.Metadata = json.RawMessage(metadata)
		l.CreatedAt = l.CreatedAt.UTC()
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

func clampLimit(limit, fallback, max int) int {
	if limit < 1 {
		return fallback
	}
	if limit > max {
		return max
	}
	return limit
}
