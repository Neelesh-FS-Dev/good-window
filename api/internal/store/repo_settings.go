package store

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"goodwind/api/internal/domain"
)

// GetPreferences returns the saved preferences. found is false when none are saved yet.
func (r *Repo) GetPreferences(ctx context.Context, userID uuid.UUID) (p domain.Preferences, found bool, err error) {
	err = r.db.QueryRow(ctx,
		`SELECT units, quiet_enabled, to_char(quiet_start, 'HH24:MI'), to_char(quiet_end, 'HH24:MI'), timezone
		   FROM user_preferences WHERE user_id = $1`, userID,
	).Scan(&p.Units, &p.QuietHours.Enabled, &p.QuietHours.Start, &p.QuietHours.End, &p.Timezone)
	if err != nil {
		if errors.Is(mapErr(err), ErrNotFound) {
			return p, false, nil
		}
		return p, false, err
	}
	return p, true, nil
}

func (r *Repo) UpsertPreferences(ctx context.Context, userID uuid.UUID, p domain.Preferences) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO user_preferences (user_id, units, quiet_enabled, quiet_start, quiet_end, timezone, updated_at)
		 VALUES ($1, $2, $3, $4::time, $5::time, $6, now())
		 ON CONFLICT (user_id) DO UPDATE SET
		   units = EXCLUDED.units, quiet_enabled = EXCLUDED.quiet_enabled,
		   quiet_start = EXCLUDED.quiet_start, quiet_end = EXCLUDED.quiet_end,
		   timezone = EXCLUDED.timezone, updated_at = now()`,
		userID, string(p.Units), p.QuietHours.Enabled, p.QuietHours.Start, p.QuietHours.End, p.Timezone)
	return err
}

// ListActivities returns saved activity settings. Missing rows are filled by the caller.
func (r *Repo) ListActivities(ctx context.Context, userID uuid.UUID) ([]domain.ActivitySetting, error) {
	rows, err := r.db.Query(ctx,
		`SELECT activity, enabled, tolerance FROM activity_settings WHERE user_id = $1 ORDER BY activity`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ActivitySetting
	for rows.Next() {
		var s domain.ActivitySetting
		var a, t string
		if err := rows.Scan(&a, &s.Enabled, &t); err != nil {
			return nil, err
		}
		s.Activity, s.Tolerance = domain.Activity(a), domain.Tolerance(t)
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repo) UpsertActivity(ctx context.Context, userID uuid.UUID, s domain.ActivitySetting) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO activity_settings (user_id, activity, enabled, tolerance)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (user_id, activity) DO UPDATE SET enabled = EXCLUDED.enabled, tolerance = EXCLUDED.tolerance`,
		userID, string(s.Activity), s.Enabled, string(s.Tolerance))
	return err
}
