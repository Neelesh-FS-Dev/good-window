package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"goodwind/api/internal/domain"
	"goodwind/api/internal/store"
)

// CreateAlertInput is an alert subscription request.
type CreateAlertInput struct {
	LocationID uuid.UUID
	Activity   domain.Activity
	MinScore   int
	MinHours   int
	Enabled    bool
}

// ListAlerts returns the user's alert subscriptions.
func (s *Service) ListAlerts(ctx context.Context, userID uuid.UUID) ([]domain.AlertSubscription, error) {
	out, err := s.d.Store.Repo().ListAlerts(ctx, userID)
	return out, mapErr(err)
}

// CreateAlert adds a subscription. One per location and activity; at most MaxAlertsPerUser.
func (s *Service) CreateAlert(ctx context.Context, userID uuid.UUID, in CreateAlertInput) (domain.AlertSubscription, error) {
	if !validActivity(in.Activity) {
		return domain.AlertSubscription{}, &ValidationError{Fields: []FieldError{{Field: "activity", Message: "unknown activity"}}}
	}
	if _, err := s.GetLocation(ctx, userID, in.LocationID); err != nil {
		return domain.AlertSubscription{}, err
	}
	var out domain.AlertSubscription
	err := s.d.Store.InTx(ctx, func(r *store.Repo) error {
		if err := r.LockUser(ctx, userID); err != nil {
			return err
		}
		n, err := r.CountAlerts(ctx, userID)
		if err != nil {
			return err
		}
		if n >= MaxAlertsPerUser {
			return fmt.Errorf("%w: at most %d alerts", ErrUnprocessable, MaxAlertsPerUser)
		}
		out, err = r.InsertAlert(ctx, domain.AlertSubscription{
			ID: uuid.New(), UserID: userID, LocationID: in.LocationID, Activity: in.Activity,
			MinScore: in.MinScore, MinHours: in.MinHours, Enabled: in.Enabled,
		})
		return err
	})
	return out, mapErr(err)
}

// UpdateAlertInput carries only the fields to change.
type UpdateAlertInput struct {
	MinScore *int
	MinHours *int
	Enabled  *bool
}

// UpdateAlert changes threshold, duration or enabled state.
func (s *Service) UpdateAlert(ctx context.Context, userID, id uuid.UUID, in UpdateAlertInput) (domain.AlertSubscription, error) {
	out, err := s.d.Store.Repo().UpdateAlert(ctx, userID, id, in.MinScore, in.MinHours, in.Enabled)
	return out, mapErr(err)
}

// DeleteAlert removes a subscription.
func (s *Service) DeleteAlert(ctx context.Context, userID, id uuid.UUID) error {
	return mapErr(s.d.Store.Repo().DeleteAlert(ctx, userID, id))
}
