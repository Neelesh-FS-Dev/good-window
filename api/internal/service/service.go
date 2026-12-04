// Package service holds the use cases. It is the only layer that combines the
// store, cache, scoring, and auth packages. HTTP handlers and the worker call it.
package service

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"goodwind/api/internal/auth"
	"goodwind/api/internal/cache"
	"goodwind/api/internal/provider"
	"goodwind/api/internal/store"
)

// Error sentinels. HTTP maps them to status codes.
var (
	ErrNotFound            = errors.New("not found")
	ErrConflict            = errors.New("conflict")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrUnprocessable       = errors.New("unprocessable")
	ErrProviderUnavailable = errors.New("provider unavailable")
)

// Limits from docs/DATA_MODEL.md.
const (
	MaxLocationsPerUser = 20
	MaxAlertsPerUser    = 50
	MaxDevicesPerUser   = 10
)

// FieldError names an invalid field for the client.
type FieldError struct {
	Field   string
	Message string
}

// ValidationError lists invalid fields. Handlers return it as 400.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "validation failed" }

// Deps are the collaborators of a Service.
type Deps struct {
	Store  *store.Store
	Cache  *cache.Cache
	Geo    provider.Geocoder
	Tokens *auth.Manager
	Clock  func() time.Time
	Log    *slog.Logger
}

// Service implements every use case.
type Service struct {
	d Deps
}

// New builds a Service. Clock defaults to time.Now.
func New(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = time.Now
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Service{d: d}
}

func (s *Service) now() time.Time { return s.d.Clock() }

// mapErr converts store sentinels to service sentinels.
func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, store.ErrConflict):
		return ErrConflict
	}
	return err
}

func wrapf(err error, format string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(format, args...), err)
}
