package postgresql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/billing"
)

const planColumns = `id, code, interval, billing_mode, name, description,
	product_rid, price_rid, unit_amount_cents, currency, limits, is_public, active, sort`

func scanPackage(row interface{ Scan(dest ...any) error }) (billing.Package, error) {
	var (
		p          billing.Package
		productRID sql.NullString
		priceRID   sql.NullString
		limitsRaw  []byte
	)
	if err := row.Scan(
		&p.ID, &p.Code, &p.Interval, &p.BillingMode, &p.Name, &p.Description,
		&productRID, &priceRID, &p.UnitAmountCents, &p.Currency, &limitsRaw,
		&p.IsPublic, &p.Active, &p.Sort,
	); err != nil {
		return billing.Package{}, fmt.Errorf("scan bil_plans: %w", err)
	}
	p.ProductRID = productRID.String
	p.PriceRID = priceRID.String
	if len(limitsRaw) > 0 {
		if err := json.Unmarshal(limitsRaw, &p.Limits); err != nil {
			return billing.Package{}, fmt.Errorf("unmarshal bil_plans.limits: %w", err)
		}
	}
	return p, nil
}

func (r *Repository) ListPublicActive(ctx context.Context) ([]billing.Package, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+planColumns+`
		 FROM bil_plans
		 WHERE is_public AND active
		 ORDER BY sort, code, interval`,
	)
	if err != nil {
		return nil, fmt.Errorf("list public bil_plans: %w", err)
	}
	defer rows.Close()
	var out []billing.Package
	for rows.Next() {
		p, err := scanPackage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *Repository) GetByID(ctx context.Context, id string) (*billing.Package, error) {
	if id == "" {
		return nil, fmt.Errorf("plan id is required")
	}
	return r.getOne(ctx, `SELECT `+planColumns+` FROM bil_plans WHERE id = $1`, id)
}

func (r *Repository) GetByCodeAndInterval(ctx context.Context, code string, interval billing.Interval) (*billing.Package, error) {
	if code == "" || !interval.IsValid() {
		return nil, fmt.Errorf("plan code and interval are required")
	}
	return r.getOne(ctx,
		`SELECT `+planColumns+`
		 FROM bil_plans
		 WHERE code = $1 AND interval = $2 AND active
		 LIMIT 1`,
		code, string(interval),
	)
}

func (r *Repository) GetByPriceRID(ctx context.Context, priceRID string) (*billing.Package, error) {
	if priceRID == "" {
		return nil, fmt.Errorf("price_rid is required")
	}
	return r.getOne(ctx, `SELECT `+planColumns+` FROM bil_plans WHERE price_rid = $1`, priceRID)
}

func (r *Repository) getOne(ctx context.Context, query string, args ...any) (*billing.Package, error) {
	row := r.pg.Conn(ctx).QueryRowContext(ctx, query, args...)
	p, err := scanPackage(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}
