package store

import (
	"context"
	"time"

	"github.com/google/uuid"

	"goodwind/api/internal/domain"
)

const locationColumns = `id, user_id, label, lat::float8, lon::float8, display_name, timezone, position, created_at`

func scanLocation(row interface{ Scan(...any) error }) (domain.Location, error) {
	var l domain.Location
	err := row.Scan(&l.ID, &l.UserID, &l.Label, &l.Latitude, &l.Longitude, &l.DisplayName, &l.Timezone, &l.Position, &l.CreatedAt)
	return l, mapErr(err)
}

func (r *Repo) ListLocations(ctx context.Context, userID uuid.UUID) ([]domain.Location, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+locationColumns+` FROM locations WHERE user_id = $1 ORDER BY position`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Location
	for rows.Next() {
		l, err := scanLocation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *Repo) GetLocation(ctx context.Context, userID, id uuid.UUID) (domain.Location, error) {
	return scanLocation(r.db.QueryRow(ctx,
		`SELECT `+locationColumns+` FROM locations WHERE id = $1 AND user_id = $2`, id, userID))
}

// InsertLocation appends a location at the end of the user's order.
func (r *Repo) InsertLocation(ctx context.Context, l domain.Location) (domain.Location, error) {
	return scanLocation(r.db.QueryRow(ctx,
		`INSERT INTO locations (id, user_id, label, lat, lon, display_name, timezone, position)
		 VALUES ($1, $2, $3, $4, $5, $6, $7,
		         (SELECT COALESCE(MAX(position) + 1, 0) FROM locations WHERE user_id = $2))
		 RETURNING `+locationColumns,
		l.ID, l.UserID, l.Label, l.Latitude, l.Longitude, l.DisplayName, l.Timezone))
}

func (r *Repo) CountLocations(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM locations WHERE user_id = $1`, userID).Scan(&n)
	return n, err
}

func (r *Repo) RenameLocation(ctx context.Context, userID, id uuid.UUID, label string) (domain.Location, error) {
	return scanLocation(r.db.QueryRow(ctx,
		`UPDATE locations SET label = $3 WHERE id = $1 AND user_id = $2 RETURNING `+locationColumns,
		id, userID, label))
}

// DeleteLocation removes a location and closes the gap in its position order.
func (r *Repo) DeleteLocation(ctx context.Context, userID, id uuid.UUID) error {
	var pos int
	err := r.db.QueryRow(ctx,
		`DELETE FROM locations WHERE id = $1 AND user_id = $2 RETURNING position`, id, userID).Scan(&pos)
	if err != nil {
		return mapErr(err)
	}
	_, err = r.db.Exec(ctx,
		`UPDATE locations SET position = position - 1 WHERE user_id = $1 AND position > $2`, userID, pos)
	return err
}

// ReorderLocations rewrites positions to match ids. The caller checks that ids is the full set.
func (r *Repo) ReorderLocations(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) error {
	// Move everything out of the way first so the unique (user_id, position) index is never violated.
	if _, err := r.db.Exec(ctx,
		`UPDATE locations SET position = position + 1000 WHERE user_id = $1`, userID); err != nil {
		return err
	}
	for i, id := range ids {
		if _, err := r.db.Exec(ctx,
			`UPDATE locations SET position = $3 WHERE id = $1 AND user_id = $2`, id, userID, i); err != nil {
			return err
		}
	}
	return nil
}

// TouchLocation records that a location was viewed, at most once per hour (throttled write).
func (r *Repo) TouchLocation(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := r.db.Exec(ctx,
		`UPDATE locations SET last_viewed_at = $2
		  WHERE id = $1 AND (last_viewed_at IS NULL OR last_viewed_at < $2 - interval '1 hour')`, id, now)
	return err
}

// ActiveLocations returns locations that need forecast refreshes: viewed since the
// cutoff, or watched by an enabled alert.
func (r *Repo) ActiveLocations(ctx context.Context, viewedSince time.Time) ([]domain.Location, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+locationColumns+` FROM locations l
		  WHERE l.last_viewed_at >= $1
		     OR EXISTS (SELECT 1 FROM alert_subscriptions s WHERE s.location_id = l.id AND s.enabled)`,
		viewedSince)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Location
	for rows.Next() {
		l, err := scanLocation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
