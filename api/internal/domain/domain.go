// Package domain holds the persisted entities shared by store, service and HTTP.
package domain

import (
	"time"

	"github.com/google/uuid"
)

type Activity string

const (
	ActivityWalk   Activity = "walk"
	ActivityRun    Activity = "run"
	ActivityCycle  Activity = "cycle"
	ActivityDining Activity = "dining"
)

type Tolerance string

const (
	ToleranceStrict   Tolerance = "strict"
	ToleranceStandard Tolerance = "standard"
	ToleranceRelaxed  Tolerance = "relaxed"
)

type Units string

const (
	UnitsMetric   Units = "metric"
	UnitsImperial Units = "imperial"
)

type Platform string

const (
	PlatformIOS     Platform = "ios"
	PlatformAndroid Platform = "android"
)

type User struct {
	ID        uuid.UUID
	CreatedAt time.Time
}

type Location struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Label       string
	Latitude    float64
	Longitude   float64
	DisplayName string
	Timezone    string
	Position    int
	CreatedAt   time.Time
}

type QuietHours struct {
	Enabled bool
	Start   string // "HH:MM" in the user's time zone
	End     string
}

type Preferences struct {
	Units      Units
	QuietHours QuietHours
	Timezone   string
}

type ActivitySetting struct {
	Activity  Activity
	Enabled   bool
	Tolerance Tolerance
}

type AlertSubscription struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	LocationID uuid.UUID
	Activity   Activity
	MinScore   int
	MinHours   int
	Enabled    bool
	CreatedAt  time.Time
}

type Device struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Platform   Platform
	PushToken  string
	CreatedAt  time.Time
	LastSeenAt time.Time
}

// DefaultPreferences are used until the user saves preferences.
func DefaultPreferences(tz string) Preferences {
	return Preferences{
		Units:      UnitsMetric,
		QuietHours: QuietHours{Enabled: true, Start: "22:00", End: "07:00"},
		Timezone:   tz,
	}
}

// DefaultActivities returns the four activities, enabled, with standard tolerance.
func DefaultActivities() []ActivitySetting {
	return []ActivitySetting{
		{ActivityWalk, true, ToleranceStandard},
		{ActivityRun, true, ToleranceStandard},
		{ActivityCycle, true, ToleranceStandard},
		{ActivityDining, true, ToleranceStandard},
	}
}
