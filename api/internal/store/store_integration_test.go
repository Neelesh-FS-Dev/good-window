package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"goodwind/api/internal/domain"
)

// testStore connects to TEST_DATABASE_URL and resets the schema. The test is skipped
// when the variable is not set, so `go test ./...` works without PostgreSQL.
func testStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	s, err := Open(ctx, url)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(s.Close)
	if _, err := s.Pool().Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	if err := Migrate(ctx, s.Pool()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return s
}

func TestMigrateIsIdempotent(t *testing.T) {
	s := testStore(t)
	if err := Migrate(context.Background(), s.Pool()); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
}

func TestLocationsOrderLimitsAndDelete(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	r := s.Repo()
	u, err := r.CreateUser(ctx, uuid.New())
	if err != nil {
		t.Fatal(err)
	}

	var ids []uuid.UUID
	for _, label := range []string{"Home", "Work", "Park"} {
		l, err := r.InsertLocation(ctx, domain.Location{
			ID: uuid.New(), UserID: u.ID, Label: label, Latitude: 18.5204, Longitude: 73.8567, Timezone: "Asia/Kolkata",
		})
		if err != nil {
			t.Fatalf("insert %s: %v", label, err)
		}
		ids = append(ids, l.ID)
	}
	if n, _ := r.CountLocations(ctx, u.ID); n != 3 {
		t.Fatalf("count = %d, want 3", n)
	}

	// Reorder: Park, Home, Work.
	want := []uuid.UUID{ids[2], ids[0], ids[1]}
	if err := s.InTx(ctx, func(tr *Repo) error { return tr.ReorderLocations(ctx, u.ID, want) }); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	list, err := r.ListLocations(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range list {
		if l.ID != want[i] || l.Position != i {
			t.Fatalf("position %d: got %s pos %d", i, l.Label, l.Position)
		}
	}

	// Delete the first; remaining positions compact to 0,1.
	if err := r.DeleteLocation(ctx, u.ID, want[0]); err != nil {
		t.Fatalf("delete: %v", err)
	}
	list, _ = r.ListLocations(ctx, u.ID)
	if len(list) != 2 || list[0].Position != 0 || list[1].Position != 1 {
		t.Fatalf("after delete: %+v", list)
	}

	// Another user cannot read or delete this location.
	other, _ := r.CreateUser(ctx, uuid.New())
	if _, err := r.GetLocation(ctx, other.ID, list[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-user get err = %v, want ErrNotFound", err)
	}
	if err := r.DeleteLocation(ctx, other.ID, list[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-user delete err = %v, want ErrNotFound", err)
	}
}

func TestPreferencesAndActivities(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	r := s.Repo()
	u, _ := r.CreateUser(ctx, uuid.New())

	if _, found, err := r.GetPreferences(ctx, u.ID); err != nil || found {
		t.Fatalf("expected no prefs yet: found=%v err=%v", found, err)
	}
	p := domain.DefaultPreferences("Asia/Kolkata")
	p.QuietHours.Start = "23:15"
	if err := r.UpsertPreferences(ctx, u.ID, p); err != nil {
		t.Fatalf("upsert prefs: %v", err)
	}
	got, found, err := r.GetPreferences(ctx, u.ID)
	if err != nil || !found || got.QuietHours.Start != "23:15" || got.Units != domain.UnitsMetric {
		t.Fatalf("prefs = %+v found=%v err=%v", got, found, err)
	}

	if err := r.UpsertActivity(ctx, u.ID, domain.ActivitySetting{Activity: domain.ActivityCycle, Enabled: false, Tolerance: domain.ToleranceRelaxed}); err != nil {
		t.Fatal(err)
	}
	acts, _ := r.ListActivities(ctx, u.ID)
	if len(acts) != 1 || acts[0].Tolerance != domain.ToleranceRelaxed || acts[0].Enabled {
		t.Fatalf("activities = %+v", acts)
	}
}

func TestAlertsConflictAndDeliveryDedupe(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	r := s.Repo()
	u, _ := r.CreateUser(ctx, uuid.New())
	loc, _ := r.InsertLocation(ctx, domain.Location{ID: uuid.New(), UserID: u.ID, Label: "Park", Latitude: 1, Longitude: 2, Timezone: "UTC"})

	a := domain.AlertSubscription{ID: uuid.New(), UserID: u.ID, LocationID: loc.ID, Activity: domain.ActivityWalk, MinScore: 60, MinHours: 2, Enabled: true}
	created, err := r.InsertAlert(ctx, a)
	if err != nil {
		t.Fatalf("insert alert: %v", err)
	}
	a.ID = uuid.New()
	if _, err := r.InsertAlert(ctx, a); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate alert err = %v, want ErrConflict", err)
	}

	start := time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC)
	end := start.Add(3 * time.Hour)
	ok, err := r.InsertDelivery(ctx, created.ID, start, end, 72.5, "1.0.0")
	if err != nil || !ok {
		t.Fatalf("first delivery: ok=%v err=%v", ok, err)
	}
	ok, _ = r.InsertDelivery(ctx, created.ID, start, end, 72.5, "1.0.0")
	if ok {
		t.Fatal("duplicate delivery inserted")
	}
	// Forecast moved the start one hour; the overlap check treats it as the same window.
	overlap, err := r.HasOverlappingDelivery(ctx, created.ID, start.Add(time.Hour), end.Add(time.Hour), start.Add(-time.Hour))
	if err != nil || !overlap {
		t.Fatalf("overlap = %v err=%v, want true", overlap, err)
	}
	// A window later in the day does not overlap.
	later, _ := r.HasOverlappingDelivery(ctx, created.ID, end.Add(5*time.Hour), end.Add(7*time.Hour), start.Add(-time.Hour))
	if later {
		t.Fatal("unrelated later window reported as overlapping")
	}
}

func TestDevicesMoveTokenAndDeleteUserCascades(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	r := s.Repo()
	u1, _ := r.CreateUser(ctx, uuid.New())
	u2, _ := r.CreateUser(ctx, uuid.New())

	d, inserted, err := r.UpsertDevice(ctx, u1.ID, domain.PlatformIOS, "apns-token-abcdefgh")
	if err != nil || !inserted {
		t.Fatalf("upsert: inserted=%v err=%v", inserted, err)
	}
	if _, inserted, _ := r.UpsertDevice(ctx, u1.ID, domain.PlatformIOS, "apns-token-abcdefgh"); inserted {
		t.Fatal("same token should update, not insert")
	}
	// Token moves to u2.
	moved, _, err := r.UpsertDevice(ctx, u2.ID, domain.PlatformIOS, "apns-token-abcdefgh")
	if err != nil || moved.UserID != u2.ID || moved.ID != d.ID {
		t.Fatalf("token did not move: %+v err=%v", moved, err)
	}
	if devs, _ := r.ListDevices(ctx, u1.ID); len(devs) != 0 {
		t.Fatalf("u1 still has devices: %+v", devs)
	}

	if err := r.DeleteUser(ctx, u2.ID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if devs, _ := r.ListDevices(ctx, u2.ID); len(devs) != 0 {
		t.Fatal("devices not cascaded on user delete")
	}
}
