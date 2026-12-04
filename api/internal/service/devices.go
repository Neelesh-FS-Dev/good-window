package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"goodwind/api/internal/domain"
	"goodwind/api/internal/store"
)

// RegisterDevice stores a push token. inserted is false when the token was already known.
func (s *Service) RegisterDevice(ctx context.Context, userID uuid.UUID, p domain.Platform, token string) (domain.Device, bool, error) {
	var (
		d        domain.Device
		inserted bool
	)
	err := s.d.Store.InTx(ctx, func(r *store.Repo) error {
		if err := r.LockUser(ctx, userID); err != nil {
			return err
		}
		existing, err := r.ListDevices(ctx, userID)
		if err != nil {
			return err
		}
		known := false
		for _, e := range existing {
			if e.PushToken == token {
				known = true
			}
		}
		if !known && len(existing) >= MaxDevicesPerUser {
			return fmt.Errorf("%w: at most %d devices", ErrUnprocessable, MaxDevicesPerUser)
		}
		d, inserted, err = r.UpsertDevice(ctx, userID, p, token)
		return err
	})
	return d, inserted, mapErr(err)
}

// ListDevices returns the user's registered devices.
func (s *Service) ListDevices(ctx context.Context, userID uuid.UUID) ([]domain.Device, error) {
	out, err := s.d.Store.Repo().ListDevices(ctx, userID)
	return out, mapErr(err)
}

// UnregisterDevice removes a device.
func (s *Service) UnregisterDevice(ctx context.Context, userID, id uuid.UUID) error {
	return mapErr(s.d.Store.Repo().DeleteDevice(ctx, userID, id))
}
