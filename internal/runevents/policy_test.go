package runevents

import (
	"testing"
	"time"
)

func TestAMonthIsPastEveryRetentionOnlyWhenItEndedBeforeTheLongestOne(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	longest := 90 * 24 * time.Hour
	for _, tc := range []struct {
		ends time.Time
		want bool
	}{
		{time.Date(2026, 9, 11, 0, 0, 0, 0, time.UTC), true},
		{time.Date(2026, 9, 12, 0, 0, 0, 0, time.UTC), false},
		{time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), true},
		{time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), false},
	} {
		if got := monthIsPastEveryRetention(tc.ends, now, longest); got != tc.want {
			t.Errorf("month ending %s = %v, want %v", tc.ends.Format(time.DateOnly), got, tc.want)
		}
	}
}

func TestTheLongestRetentionDecidesWhatIsDroppable(t *testing.T) {
	t.Parallel()
	if got := longestRetention([]time.Duration{time.Hour, 48 * time.Hour, 24 * time.Hour}); got != 48*time.Hour {
		t.Errorf("longest = %v", got)
	}
}

func TestPartitionSpanReadsOnlyMonthlyNames(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"run_events_202601":   true,
		"run_events_20260101": false,
		"run_events_2026":     false,
		"run_events_202613":   false,
		"audit_events_202601": false,
	} {
		starts, ends, ok := partitionSpan(name)
		if ok != want {
			t.Errorf("partitionSpan(%s) = %v", name, ok)
		}
		if ok && (starts.Month() != time.January || ends.Month() != time.February) {
			t.Errorf("partitionSpan(%s) = %v to %v", name, starts, ends)
		}
	}
}
