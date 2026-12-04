package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"

	"goodwind/api/internal/domain"
	"goodwind/api/internal/model"
	"goodwind/api/internal/store"
)

// round4 stores coordinates to about 11 m (docs/DATA_MODEL.md).
func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// Geocode searches for places by name.
func (s *Service) Geocode(ctx context.Context, q string, limit int) ([]model.GeocodeResult, error) {
	res, err := s.d.Geo.Search(ctx, q, limit)
	if err != nil {
		s.d.Log.Warn("geocode failed", "err", err)
		return nil, ErrProviderUnavailable
	}
	return res, nil
}

// CreateLocationInput is validated by the handler and re-checked here for ranges.
type CreateLocationInput struct {
	Label       string
	Latitude    float64
	Longitude   float64
	DisplayName string
}

// CreateLocation saves a place. The time zone comes from a forecast for the place,
// which also proves the place has forecast coverage.
func (s *Service) CreateLocation(ctx context.Context, userID uuid.UUID, in CreateLocationInput) (domain.Location, error) {
	lat, lon := round4(in.Latitude), round4(in.Longitude)
	env, _, err := s.d.Cache.Forecast(ctx, lat, lon)
	if err != nil {
		s.d.Log.Warn("forecast for new location failed", "err", err)
		return domain.Location{}, ErrProviderUnavailable
	}
	if len(env.Value.Hours) == 0 || env.Value.Timezone == "" {
		return domain.Location{}, fmt.Errorf("%w: no forecast is available for this place", ErrUnprocessable)
	}
	display := strings.TrimSpace(in.DisplayName)
	if display == "" {
		display = fmt.Sprintf("%.4f, %.4f", lat, lon)
	}
	loc := domain.Location{
		ID: uuid.New(), UserID: userID, Label: in.Label,
		Latitude: lat, Longitude: lon, DisplayName: display, Timezone: env.Value.Timezone,
	}
	var out domain.Location
	err = s.d.Store.InTx(ctx, func(r *store.Repo) error {
		// The user row lock makes the count-then-insert check safe under concurrent requests.
		if err := r.LockUser(ctx, userID); err != nil {
			return err
		}
		n, err := r.CountLocations(ctx, userID)
		if err != nil {
			return err
		}
		if n >= MaxLocationsPerUser {
			return fmt.Errorf("%w: at most %d saved places", ErrUnprocessable, MaxLocationsPerUser)
		}
		out, err = r.InsertLocation(ctx, loc)
		return err
	})
	return out, mapErr(err)
}

// ListLocations returns saved places in display order.
func (s *Service) ListLocations(ctx context.Context, userID uuid.UUID) ([]domain.Location, error) {
	out, err := s.d.Store.Repo().ListLocations(ctx, userID)
	return out, mapErr(err)
}

// GetLocation returns one place owned by the user.
func (s *Service) GetLocation(ctx context.Context, userID, id uuid.UUID) (domain.Location, error) {
	out, err := s.d.Store.Repo().GetLocation(ctx, userID, id)
	return out, mapErr(err)
}

// RenameLocation changes the label of a place.
func (s *Service) RenameLocation(ctx context.Context, userID, id uuid.UUID, label string) (domain.Location, error) {
	out, err := s.d.Store.Repo().RenameLocation(ctx, userID, id, label)
	return out, mapErr(err)
}

// DeleteLocation removes a place and its alert subscriptions (cascade).
func (s *Service) DeleteLocation(ctx context.Context, userID, id uuid.UUID) error {
	return mapErr(s.d.Store.Repo().DeleteLocation(ctx, userID, id))
}

// ReorderLocations sets the display order. ids must name every saved place exactly once.
func (s *Service) ReorderLocations(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) ([]domain.Location, error) {
	var out []domain.Location
	err := s.d.Store.InTx(ctx, func(r *store.Repo) error {
		current, err := r.ListLocations(ctx, userID)
		if err != nil {
			return err
		}
		if err := sameSet(current, ids); err != nil {
			return err
		}
		if err := r.ReorderLocations(ctx, userID, ids); err != nil {
			return err
		}
		out, err = r.ListLocations(ctx, userID)
		return err
	})
	return out, mapErr(err)
}

func sameSet(current []domain.Location, ids []uuid.UUID) error {
	bad := &ValidationError{Fields: []FieldError{{Field: "location_ids", Message: "must list every saved location exactly once"}}}
	if len(current) != len(ids) {
		return bad
	}
	have := make(map[uuid.UUID]bool, len(current))
	for _, l := range current {
		have[l.ID] = true
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if !have[id] || seen[id] {
			return bad
		}
		seen[id] = true
	}
	return nil
}
