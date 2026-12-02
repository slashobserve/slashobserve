package queryproxy

import (
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/pkg/spec"
)

func TestNamedTimeZoneIsOnlyAnIANANameTheServerCanUse(t *testing.T) {
	for _, tc := range []struct{ zone, want string }{
		{"", ""},
		{spec.TimezoneUTC, ""},
		{spec.TimezoneBrowser, ""},
		{"Asia/Kolkata", "Asia/Kolkata"},
	} {
		if got := namedTimeZone(&spec.Dashboard{Timezone: tc.zone}); got != tc.want {
			t.Errorf("zone %q = %q, want %q", tc.zone, got, tc.want)
		}
	}
}

func TestFloorInFloorsTheWallClockOfTheZone(t *testing.T) {
	kolkata, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		t    time.Time
		unit time.Duration
		loc  *time.Location
		want time.Time
	}{
		{"UTC", time.Date(2026, 10, 18, 15, 20, 0, 0, time.UTC), 24 * time.Hour, time.UTC, time.Date(2026, 10, 18, 0, 0, 0, 0, time.UTC)},
		{"nil is UTC", time.Date(2026, 10, 18, 15, 20, 0, 0, time.UTC), time.Hour, nil, time.Date(2026, 10, 18, 15, 0, 0, 0, time.UTC)},
		{"half hour offset", time.Date(2026, 10, 18, 3, 10, 0, 0, kolkata), 24 * time.Hour, kolkata, time.Date(2026, 10, 18, 0, 0, 0, 0, kolkata)},
		{"hour in a half hour zone", time.Date(2026, 10, 18, 3, 10, 0, 0, kolkata), time.Hour, kolkata, time.Date(2026, 10, 18, 3, 0, 0, 0, kolkata)},
		{"day after a spring forward", time.Date(2026, 3, 8, 10, 0, 0, 0, newYork), 24 * time.Hour, newYork, time.Date(2026, 3, 8, 0, 0, 0, 0, newYork)},
		{"day after a fall back", time.Date(2026, 11, 1, 10, 0, 0, 0, newYork), 24 * time.Hour, newYork, time.Date(2026, 11, 1, 0, 0, 0, 0, newYork)},
	} {
		got := FloorIn(tc.t, tc.unit, tc.loc)
		if !got.Equal(tc.want) {
			t.Errorf("%s: FloorIn = %v, want %v", tc.name, got, tc.want)
		}
		if got.After(tc.t) {
			t.Errorf("%s: %v is after %v", tc.name, got, tc.t)
		}
	}
}

func TestFloorInNeverMovesForwardInTheRepeatedHour(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 11, 1, 4, 0, 0, 0, time.UTC)
	for minute := range 180 {
		at := start.Add(time.Duration(minute) * time.Minute)
		for _, unit := range []time.Duration{time.Hour, 2 * time.Hour, 24 * time.Hour} {
			if got := FloorIn(at, unit, newYork); got.After(at) || at.Sub(got) > unit+time.Hour {
				t.Fatalf("FloorIn(%v, %v) = %v", at, unit, got)
			}
		}
	}
}

func TestQueryTimeZoneTakesTheRequestZoneOverTheDashboard(t *testing.T) {
	kolkata, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	browser := &spec.Dashboard{Timezone: spec.TimezoneBrowser}
	for _, tc := range []struct {
		name string
		req  Request
		want string
	}{
		{"browser without a zone", Request{Dashboard: browser}, ""},
		{"browser in UTC", Request{Dashboard: browser, Zone: time.UTC}, ""},
		{"browser in a zone", Request{Dashboard: browser, Zone: kolkata}, "Asia/Kolkata"},
		{"named zone", Request{Dashboard: &spec.Dashboard{Timezone: "Europe/Berlin"}}, "Europe/Berlin"},
	} {
		if got := queryTimeZone(tc.req); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := requestLocation(Request{Dashboard: &spec.Dashboard{Timezone: "Europe/Berlin"}}); got.String() != "Europe/Berlin" {
		t.Errorf("location of a named zone = %v", got)
	}
	if got := requestLocation(Request{Dashboard: browser}); got != time.UTC {
		t.Errorf("location of a browser dashboard without a zone = %v", got)
	}
}
