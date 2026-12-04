package store

import (
	"context"
	"time"

	"github.com/google/uuid"

	"goodwind/api/internal/domain"
)

const alertColumns = `id, user_id, location_id, activity, min_score, min_hours, enabled, created_at`

func scanAlert(row interface{ Scan(...any) error }) (domain.AlertSubscription, error) {
	var a domain.AlertSubscription
	var act string
	err := row.Scan(&a.ID, &a.UserID, &a.LocationID, &act, &a.MinScore, &a.MinHours, &a.Enabled, &a.CreatedAt)
	a.Activity = domain.Activity(act)
	return a, mapErr(err)
}

func (r *Repo) ListAlerts(ctx context.Context, userID uuid.UUID) ([]domain.AlertSubscription, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+alertColumns+` FROM alert_subscriptions WHERE user_id = $1 ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AlertSubscription
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *Repo) CountAlerts(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM alert_subscriptions WHERE user_id = $1`, userID).Scan(&n)
	return n, err
}

func (r *Repo) GetAlert(ctx context.Context, userID, id uuid.UUID) (domain.AlertSubscription, error) {
	return scanAlert(r.db.QueryRow(ctx,
		`SELECT `+alertColumns+` FROM alert_subscriptions WHERE id = $1 AND user_id = $2`, id, userID))
}

func (r *Repo) InsertAlert(ctx context.Context, a domain.AlertSubscription) (domain.AlertSubscription, error) {
	return scanAlert(r.db.QueryRow(ctx,
		`INSERT INTO alert_subscriptions (id, user_id, location_id, activity, min_score, min_hours, enabled)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+alertColumns,
		a.ID, a.UserID, a.LocationID, string(a.Activity), a.MinScore, a.MinHours, a.Enabled))
}

// UpdateAlert applies only the non-nil fields.
func (r *Repo) UpdateAlert(ctx context.Context, userID, id uuid.UUID, minScore, minHours *int, enabled *bool) (domain.AlertSubscription, error) {
	return scanAlert(r.db.QueryRow(ctx,
		`UPDATE alert_subscriptions SET
		   min_score = COALESCE($3, min_score),
		   min_hours = COALESCE($4, min_hours),
		   enabled   = COALESCE($5, enabled)
		 WHERE id = $1 AND user_id = $2 RETURNING `+alertColumns,
		id, userID, minScore, minHours, enabled))
}

func (r *Repo) DeleteAlert(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM alert_subscriptions WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListEnabledAlerts returns every enabled subscription for the worker.
func (r *Repo) ListEnabledAlerts(ctx context.Context) ([]domain.AlertSubscription, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+alertColumns+` FROM alert_subscriptions WHERE enabled ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.AlertSubscription
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// HasOverlappingDelivery reports whether a notified window for the subscription
// overlaps [start, end) and ended after since. Such a window is the same window (ADR-0005).
func (r *Repo) HasOverlappingDelivery(ctx context.Context, subID uuid.UUID, start, end, since time.Time) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS (
		   SELECT 1 FROM alert_deliveries
		    WHERE subscription_id = $1
		      AND window_start < $3
		      AND window_end > $2
		      AND window_end > $4)`,
		subID, start, end, since).Scan(&exists)
	return exists, err
}

// InsertDelivery records a sent alert. It returns false if the window was already recorded.
func (r *Repo) InsertDelivery(ctx context.Context, subID uuid.UUID, start, end time.Time, score float64, version string) (bool, error) {
	tag, err := r.db.Exec(ctx,
		`INSERT INTO alert_deliveries (id, subscription_id, window_start, window_end, window_score, scoring_version)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (subscription_id, window_start) DO NOTHING`,
		uuid.New(), subID, start, end, score, version)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
