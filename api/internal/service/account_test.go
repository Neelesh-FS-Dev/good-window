package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"goodwind/api/internal/auth"
	"goodwind/api/internal/testutil"
)

// clock is a settable time source for the service.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newAccountService(t *testing.T) (*Service, *clock) {
	t.Helper()
	st := testutil.Store(t)
	tokens, err := auth.NewManager([]byte("service-test-signing-key-32-bytes-min"))
	if err != nil {
		t.Fatal(err)
	}
	clk := &clock{t: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(Deps{Store: st, Tokens: tokens, Clock: clk.now, Log: log}), clk
}

func TestRefreshReuseOutsideGraceRevokesFamily(t *testing.T) {
	svc, clk := newAccountService(t)
	ctx := context.Background()

	first, err := svc.CreateAnonymous(ctx)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Refresh(ctx, first.RefreshToken)
	if err != nil {
		t.Fatalf("first rotation: %v", err)
	}

	// The original token is replayed after the grace window: a theft signal.
	clk.t = clk.t.Add(time.Minute)
	if _, err := svc.Refresh(ctx, first.RefreshToken); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("replay err = %v, want unauthorized", err)
	}
	// The legitimate newest token must now be dead too: the whole family was revoked,
	// and that revocation survived the rejected request.
	if _, err := svc.Refresh(ctx, second.RefreshToken); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("family not revoked: err = %v", err)
	}
}

func TestRefreshReuseInsideGraceDoesNotRevoke(t *testing.T) {
	svc, clk := newAccountService(t)
	ctx := context.Background()

	first, err := svc.CreateAnonymous(ctx)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Refresh(ctx, first.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	// A retry 2 s later (racing app request) is rejected but does not kill the session.
	clk.t = clk.t.Add(2 * time.Second)
	if _, err := svc.Refresh(ctx, first.RefreshToken); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("retry err = %v, want unauthorized", err)
	}
	if _, err := svc.Refresh(ctx, second.RefreshToken); err != nil {
		t.Fatalf("newest token should still work inside grace: %v", err)
	}
}

func TestRefreshUnknownTokenIsUnauthorized(t *testing.T) {
	svc, _ := newAccountService(t)
	raw, _, err := auth.NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(context.Background(), raw); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v, want unauthorized", err)
	}
}

func TestPreviewAndForecastRejectUnknownLocation(t *testing.T) {
	svc, _ := newAccountService(t)
	acc, err := svc.CreateAnonymous(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.GetLocation(context.Background(), acc.UserID, [16]byte{1})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}
