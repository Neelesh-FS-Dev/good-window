package store

import (
	"context"

	"github.com/google/uuid"

	"goodwind/api/internal/domain"
)

// UpsertDevice registers a push token. A token already on another account moves to
// this one (a reinstalled app gets a new anonymous account).
func (r *Repo) UpsertDevice(ctx context.Context, userID uuid.UUID, p domain.Platform, token string) (domain.Device, bool, error) {
	var d domain.Device
	var plat string
	var inserted bool
	err := r.db.QueryRow(ctx,
		`INSERT INTO push_devices (id, user_id, platform, push_token)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (push_token) DO UPDATE SET
		   user_id = EXCLUDED.user_id, platform = EXCLUDED.platform, last_seen_at = now()
		 RETURNING id, user_id, platform, push_token, created_at, last_seen_at, (xmax = 0)`,
		uuid.New(), userID, string(p), token,
	).Scan(&d.ID, &d.UserID, &plat, &d.PushToken, &d.CreatedAt, &d.LastSeenAt, &inserted)
	d.Platform = domain.Platform(plat)
	return d, inserted, mapErr(err)
}

func (r *Repo) ListDevices(ctx context.Context, userID uuid.UUID) ([]domain.Device, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, user_id, platform, push_token, created_at, last_seen_at
		   FROM push_devices WHERE user_id = $1 ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Device
	for rows.Next() {
		var d domain.Device
		var plat string
		if err := rows.Scan(&d.ID, &d.UserID, &plat, &d.PushToken, &d.CreatedAt, &d.LastSeenAt); err != nil {
			return nil, err
		}
		d.Platform = domain.Platform(plat)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *Repo) DeleteDevice(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM push_devices WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteDeviceByToken removes a token the push provider reported as invalid.
func (r *Repo) DeleteDeviceByToken(ctx context.Context, token string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM push_devices WHERE push_token = $1`, token)
	return err
}
