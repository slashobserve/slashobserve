package presence

import (
	"testing"
	"time"
)

func TestPresenceIsWorkingThenListeningWithinTheWindowElseOffline(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	cases := []struct {
		name          string
		seenAt        time.Time
		seen, working bool
		want          State
	}{
		{"working while never seen", time.Time{}, false, true, Working},
		{"working wins over stale", now.Add(-time.Hour), true, true, Working},
		{"seen just now", now, true, false, Listening},
		{"seen at the window edge", now.Add(-ListenWindow), true, false, Listening},
		{"seen just past the window", now.Add(-ListenWindow - time.Nanosecond), true, false, Offline},
		{"never seen", now, false, false, Offline},
	}
	for _, c := range cases {
		if got := Of(c.seenAt, c.seen, c.working, now); got != c.want {
			t.Errorf("%s: Of = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTheDocumentedStatesMatchTheConstants(t *testing.T) {
	t.Parallel()
	want := []State{Working, Listening, Offline}
	if len(States.States) != len(want) {
		t.Fatalf("States has %d states, want %d", len(States.States), len(want))
	}
	for i, s := range States.States {
		if State(s.Name) != want[i] || s.When == "" {
			t.Errorf("state %d = %+v, want name %q with a description", i, s, want[i])
		}
	}
}
