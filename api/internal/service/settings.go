package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"goodwind/api/internal/domain"
	"goodwind/api/internal/store"
)

// GetPreferences returns saved preferences, or defaults with UTC until the app saves them.
func (s *Service) GetPreferences(ctx context.Context, userID uuid.UUID) (domain.Preferences, error) {
	p, found, err := s.d.Store.Repo().GetPreferences(ctx, userID)
	if err != nil {
		return domain.Preferences{}, mapErr(err)
	}
	if !found {
		return domain.DefaultPreferences("UTC"), nil
	}
	return p, nil
}

// PutPreferences replaces preferences after checking the time zone.
func (s *Service) PutPreferences(ctx context.Context, userID uuid.UUID, p domain.Preferences) (domain.Preferences, error) {
	if _, err := time.LoadLocation(p.Timezone); err != nil {
		return domain.Preferences{}, &ValidationError{Fields: []FieldError{{Field: "timezone", Message: "must be an IANA time zone name"}}}
	}
	err := s.d.Store.InTx(ctx, func(r *store.Repo) error {
		if err := r.LockUser(ctx, userID); err != nil {
			return err
		}
		return r.UpsertPreferences(ctx, userID, p)
	})
	if err != nil {
		return domain.Preferences{}, mapErr(err)
	}
	return p, nil
}

// GetActivities returns settings for all four activities. Missing rows use defaults.
func (s *Service) GetActivities(ctx context.Context, userID uuid.UUID) ([]domain.ActivitySetting, error) {
	saved, err := s.d.Store.Repo().ListActivities(ctx, userID)
	if err != nil {
		return nil, mapErr(err)
	}
	return fillActivities(saved), nil
}

// PutActivities replaces settings. items must contain each activity exactly once.
func (s *Service) PutActivities(ctx context.Context, userID uuid.UUID, items []domain.ActivitySetting) ([]domain.ActivitySetting, error) {
	seen := map[domain.Activity]bool{}
	for _, it := range items {
		if seen[it.Activity] {
			return nil, &ValidationError{Fields: []FieldError{{Field: "items", Message: "each activity must appear once"}}}
		}
		seen[it.Activity] = true
	}
	if len(seen) != 4 {
		return nil, &ValidationError{Fields: []FieldError{{Field: "items", Message: "must include all four activities"}}}
	}
	err := s.d.Store.InTx(ctx, func(r *store.Repo) error {
		for _, it := range items {
			if err := r.UpsertActivity(ctx, userID, it); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return items, nil
}

// fillActivities returns the four activities in order, using defaults for missing ones.
func fillActivities(saved []domain.ActivitySetting) []domain.ActivitySetting {
	byAct := map[domain.Activity]domain.ActivitySetting{}
	for _, s := range saved {
		byAct[s.Activity] = s
	}
	out := make([]domain.ActivitySetting, 0, 4)
	for _, def := range domain.DefaultActivities() {
		if s, ok := byAct[def.Activity]; ok {
			out = append(out, s)
		} else {
			out = append(out, def)
		}
	}
	return out
}

// toleranceFor returns the saved tolerance for an activity (standard when unset).
func (s *Service) toleranceFor(ctx context.Context, userID uuid.UUID, act domain.Activity) (domain.Tolerance, error) {
	items, err := s.GetActivities(ctx, userID)
	if err != nil {
		return domain.ToleranceStandard, err
	}
	for _, it := range items {
		if it.Activity == act {
			return it.Tolerance, nil
		}
	}
	return domain.ToleranceStandard, nil
}
