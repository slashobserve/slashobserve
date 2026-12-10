package runevents

import (
	"slices"
	"time"
)

const (
	MonthsAhead = 3
	deleteBatch = 5000
)

func expiredBefore(now time.Time, retention time.Duration) time.Time {
	return now.Add(-retention)
}

func longestRetention(retentions []time.Duration) time.Duration {
	return slices.Max(retentions)
}

func monthIsPastEveryRetention(monthEnds, now time.Time, longest time.Duration) bool {
	return !monthEnds.After(expiredBefore(now, longest))
}
