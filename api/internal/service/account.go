package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"goodwind/api/internal/auth"
	"goodwind/api/internal/domain"
	"goodwind/api/internal/store"
)

// AuthTokens is returned by account creation and refresh.
type AuthTokens struct {
	UserID       uuid.UUID
	AccessToken  string
	ExpiresIn    int
	RefreshToken string
}

// CreateAnonymous creates an account and its first token family.
func (s *Service) CreateAnonymous(ctx context.Context) (AuthTokens, error) {
	id := uuid.New()
	raw, hash, err := auth.NewRefreshToken()
	if err != nil {
		return AuthTokens{}, err
	}
	family := uuid.New()
	err = s.d.Store.InTx(ctx, func(r *store.Repo) error {
		if _, err := r.CreateUser(ctx, id); err != nil {
			return err
		}
		return r.InsertRefreshToken(ctx, id, family, hash, s.now().Add(auth.RefreshTTL))
	})
	if err != nil {
		return AuthTokens{}, wrapf(err, "create anonymous account")
	}
	return s.issue(id, raw)
}

// Refresh rotates a refresh token. Presenting a token that was already used outside
// the grace window revokes its whole family (reuse detection, ADR-0004).
func (s *Service) Refresh(ctx context.Context, raw string) (AuthTokens, error) {
	hash := auth.HashRefreshToken(raw)
	now := s.now()
	var next string
	var userID uuid.UUID
	denied := false
	// Rejections return nil from the transaction so that any revocation is committed.
	// Returning an error would roll the revocation back.
	err := s.d.Store.InTx(ctx, func(r *store.Repo) error {
		row, err := r.LockRefreshToken(ctx, hash)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				denied = true
				return nil
			}
			return err
		}
		switch {
		case row.RevokedAt != nil, !row.ExpiresAt.After(now):
			denied = true
			return nil
		case row.UsedAt != nil:
			// shortcut: a 10 s grace window absorbs app retries that race a refresh; only reuse after it revokes the family.
			if now.Sub(*row.UsedAt) > 10*time.Second {
				s.d.Log.Warn("refresh token reuse detected; revoking family", "user_id", row.UserID)
				if err := r.RevokeFamily(ctx, row.FamilyID); err != nil {
					return err
				}
			}
			denied = true
			return nil
		}
		if err := r.MarkRefreshUsed(ctx, row.ID, now); err != nil {
			return err
		}
		newRaw, newHash, err := auth.NewRefreshToken()
		if err != nil {
			return err
		}
		next, userID = newRaw, row.UserID
		return r.InsertRefreshToken(ctx, row.UserID, row.FamilyID, newHash, now.Add(auth.RefreshTTL))
	})
	if err != nil {
		return AuthTokens{}, mapErr(err)
	}
	if denied {
		return AuthTokens{}, ErrUnauthorized
	}
	return s.issue(userID, next)
}

// Logout revokes the token family. An unknown token is not an error.
func (s *Service) Logout(ctx context.Context, raw string) error {
	return mapErr(s.d.Store.Repo().RevokeByHash(ctx, auth.HashRefreshToken(raw)))
}

func (s *Service) issue(userID uuid.UUID, refresh string) (AuthTokens, error) {
	access, expires, err := s.d.Tokens.IssueAccess(userID)
	if err != nil {
		return AuthTokens{}, err
	}
	return AuthTokens{UserID: userID, AccessToken: access, ExpiresIn: expires, RefreshToken: refresh}, nil
}

// Account is the public view of a user.
type Account struct {
	UserID    uuid.UUID
	CreatedAt time.Time
}

// Me returns the account.
func (s *Service) Me(ctx context.Context, userID uuid.UUID) (Account, error) {
	u, err := s.d.Store.Repo().GetUser(ctx, userID)
	if err != nil {
		return Account{}, mapErr(err)
	}
	return Account{UserID: u.ID, CreatedAt: u.CreatedAt}, nil
}

// DeleteAccount removes the user and, by cascade, all of their data.
func (s *Service) DeleteAccount(ctx context.Context, userID uuid.UUID) error {
	return mapErr(s.d.Store.Repo().DeleteUser(ctx, userID))
}

// Export is every record held for the user. Push tokens are not included (see DTO).
type Export struct {
	ExportedAt  time.Time
	Account     Account
	Preferences domain.Preferences
	Activities  []domain.ActivitySetting
	Locations   []domain.Location
	Alerts      []domain.AlertSubscription
	Devices     []domain.Device
}

// ExportAccount gathers the user's data. It reads in one transaction so the export is consistent.
func (s *Service) ExportAccount(ctx context.Context, userID uuid.UUID) (Export, error) {
	var out Export
	out.ExportedAt = s.now().UTC()
	err := s.d.Store.InTx(ctx, func(r *store.Repo) error {
		u, err := r.GetUser(ctx, userID)
		if err != nil {
			return err
		}
		out.Account = Account{UserID: u.ID, CreatedAt: u.CreatedAt}
		prefs, found, err := r.GetPreferences(ctx, userID)
		if err != nil {
			return err
		}
		if !found {
			prefs = domain.DefaultPreferences("UTC")
		}
		out.Preferences = prefs
		saved, err := r.ListActivities(ctx, userID)
		if err != nil {
			return err
		}
		out.Activities = fillActivities(saved)
		if out.Locations, err = r.ListLocations(ctx, userID); err != nil {
			return err
		}
		if out.Alerts, err = r.ListAlerts(ctx, userID); err != nil {
			return err
		}
		out.Devices, err = r.ListDevices(ctx, userID)
		return err
	})
	if err != nil {
		return Export{}, mapErr(err)
	}
	return out, nil
}

// Source describes one data source and its required attribution.
type Source struct {
	ID          string
	Role        string
	Name        string
	Attribution string
	LicenseURL  string
	URL         string
}

// Sources is the attribution list (docs/PROVIDERS.md).
var Sources = []Source{
	{
		ID: "open-meteo", Role: "forecast", Name: "Open-Meteo forecast",
		Attribution: "Weather data by Open-Meteo.com",
		LicenseURL:  "https://creativecommons.org/licenses/by/4.0/",
		URL:         "https://open-meteo.com/",
	},
	{
		ID: "open-meteo-air", Role: "air_quality", Name: "Air quality (CAMS via Open-Meteo)",
		Attribution: "Air quality data: Copernicus Atmosphere Monitoring Service (CAMS) via Open-Meteo.com",
		LicenseURL:  "https://atmosphere.copernicus.eu/",
		URL:         "https://open-meteo.com/en/docs/air-quality-api",
	},
	{
		ID: "open-meteo-geocoding", Role: "geocoding", Name: "Place search (Open-Meteo)",
		Attribution: "Place search by Open-Meteo.com",
		LicenseURL:  "https://creativecommons.org/licenses/by/4.0/",
		URL:         "https://open-meteo.com/en/docs/geocoding-api",
	},
}
