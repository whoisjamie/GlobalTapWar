package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

type TelegramPayment struct {
	UserID                  int64           `json:"user_id"`
	SKU                     string          `json:"sku"`
	TelegramPaymentChargeID string          `json:"telegram_payment_charge_id"`
	ProviderPaymentChargeID string          `json:"provider_payment_charge_id"`
	Amount                  int             `json:"amount"`
	Currency                string          `json:"currency"`
	InvoicePayload          string          `json:"invoice_payload"`
	RawPayload              json.RawMessage `json:"raw_payload"`
}

type PaymentSummary struct {
	ID                      int64     `json:"id"`
	UserID                  int64     `json:"user_id"`
	SKU                     string    `json:"sku"`
	Provider                string    `json:"provider"`
	ProviderChargeID        string    `json:"provider_charge_id"`
	TelegramPaymentChargeID string    `json:"telegram_payment_charge_id"`
	Amount                  int       `json:"amount"`
	Currency                string    `json:"currency"`
	Status                  string    `json:"status"`
	CreatedAt               time.Time `json:"created_at"`
}

type Payments struct {
	db *sql.DB
}

func NewPayments(db *sql.DB) *Payments {
	return &Payments{db: db}
}

func (r *Payments) RecordTelegramPayment(ctx context.Context, p TelegramPayment) (bool, error) {
	if p.RawPayload == nil {
		p.RawPayload = json.RawMessage(`{}`)
	}
	if p.Currency == "" {
		p.Currency = "XTR"
	}
	chargeID := p.TelegramPaymentChargeID
	if chargeID == "" {
		chargeID = p.ProviderPaymentChargeID
	}
	if chargeID == "" {
		return false, fmt.Errorf("telegram payment missing charge id")
	}

	var id int64
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO payments
		    (user_id, provider, provider_charge_id, amount, currency, status, sku,
		     telegram_payment_charge_id, provider_payment_charge_id, raw_payload, paid_at, granted_at)
		VALUES ($1, 'telegram_stars', $2, $3, $4, 'paid', $5, $6, $7, $8, now(), now())
		ON CONFLICT (provider, provider_charge_id) DO NOTHING
		RETURNING id
	`, p.UserID, chargeID, p.Amount, p.Currency, p.SKU, p.TelegramPaymentChargeID, p.ProviderPaymentChargeID, p.RawPayload).Scan(&id)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, fmt.Errorf("record telegram payment: %w", err)
	}
	return true, nil
}

func (r *Payments) ListRecent(ctx context.Context, limit int) ([]PaymentSummary, error) {
	if limit < 1 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, COALESCE(sku, ''), provider, provider_charge_id,
		       COALESCE(telegram_payment_charge_id, ''), amount, currency, status, created_at
		FROM payments
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list recent payments: %w", err)
	}
	defer rows.Close()

	var out []PaymentSummary
	for rows.Next() {
		var p PaymentSummary
		if err := rows.Scan(&p.ID, &p.UserID, &p.SKU, &p.Provider, &p.ProviderChargeID, &p.TelegramPaymentChargeID, &p.Amount, &p.Currency, &p.Status, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.CreatedAt = p.CreatedAt.UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}
