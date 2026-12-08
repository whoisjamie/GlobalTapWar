package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

type Product struct {
	SKU             string          `json:"sku"`
	Title           string          `json:"title"`
	Description     string          `json:"description"`
	Kind            string          `json:"kind"`
	PriceXTR        int             `json:"price_xtr"`
	Credits         int             `json:"credits"`
	DurationSeconds *int            `json:"duration_seconds,omitempty"`
	EntitlementType *string         `json:"entitlement_type,omitempty"`
	Metadata        json.RawMessage `json:"metadata"`
	Active          bool            `json:"active"`
	SortOrder       int             `json:"sort_order"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type Products struct {
	db *sql.DB
}

func NewProducts(db *sql.DB) *Products {
	return &Products{db: db}
}

func (r *Products) ListActive(ctx context.Context) ([]Product, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT sku, title, description, kind, price_xtr, credits, duration_seconds,
		       entitlement_type, metadata, active, sort_order, created_at, updated_at
		FROM product_catalog
		WHERE active = true
		ORDER BY sort_order ASC, price_xtr ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	var products []Product
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	return products, rows.Err()
}

func (r *Products) ListAll(ctx context.Context) ([]Product, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT sku, title, description, kind, price_xtr, credits, duration_seconds,
		       entitlement_type, metadata, active, sort_order, created_at, updated_at
		FROM product_catalog
		ORDER BY sort_order ASC, sku ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list all products: %w", err)
	}
	defer rows.Close()

	var products []Product
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		products = append(products, p)
	}
	return products, rows.Err()
}

func (r *Products) GetActiveBySKU(ctx context.Context, sku string) (*Product, bool, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT sku, title, description, kind, price_xtr, credits, duration_seconds,
		       entitlement_type, metadata, active, sort_order, created_at, updated_at
		FROM product_catalog
		WHERE sku = $1 AND active = true
	`, sku)

	p, err := scanProduct(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, false, nil
		}
		return nil, false, err
	}
	return &p, true, nil
}

func (r *Products) Upsert(ctx context.Context, p Product) error {
	if p.Metadata == nil {
		p.Metadata = json.RawMessage(`{}`)
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO product_catalog
		    (sku, title, description, kind, price_xtr, credits, duration_seconds, entitlement_type, metadata, active, sort_order, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now())
		ON CONFLICT (sku) DO UPDATE
		SET title = EXCLUDED.title,
		    description = EXCLUDED.description,
		    kind = EXCLUDED.kind,
		    price_xtr = EXCLUDED.price_xtr,
		    credits = EXCLUDED.credits,
		    duration_seconds = EXCLUDED.duration_seconds,
		    entitlement_type = EXCLUDED.entitlement_type,
		    metadata = EXCLUDED.metadata,
		    active = EXCLUDED.active,
		    sort_order = EXCLUDED.sort_order,
		    updated_at = now()
	`, p.SKU, p.Title, p.Description, p.Kind, p.PriceXTR, p.Credits, p.DurationSeconds, p.EntitlementType, p.Metadata, p.Active, p.SortOrder)
	if err != nil {
		return fmt.Errorf("upsert product: %w", err)
	}
	return nil
}

type productScanner interface {
	Scan(dest ...interface{}) error
}

func scanProduct(row productScanner) (Product, error) {
	var p Product
	var duration sql.NullInt64
	var entitlement sql.NullString
	var metadata []byte
	err := row.Scan(
		&p.SKU,
		&p.Title,
		&p.Description,
		&p.Kind,
		&p.PriceXTR,
		&p.Credits,
		&duration,
		&entitlement,
		&metadata,
		&p.Active,
		&p.SortOrder,
		&p.CreatedAt,
		&p.UpdatedAt,
	)
	if err != nil {
		return Product{}, err
	}
	if duration.Valid {
		v := int(duration.Int64)
		p.DurationSeconds = &v
	}
	if entitlement.Valid {
		v := entitlement.String
		p.EntitlementType = &v
	}
	if len(metadata) == 0 {
		metadata = []byte(`{}`)
	}
	p.Metadata = json.RawMessage(metadata)
	p.CreatedAt = p.CreatedAt.UTC()
	p.UpdatedAt = p.UpdatedAt.UTC()
	return p, nil
}
