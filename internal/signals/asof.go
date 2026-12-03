package signals

import (
	"errors"
	"strings"
	"time"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/pkg/spec"
)

var errAsOfRole = errors.New("as_of needs the Admin role")

// AsOf reads a replay time the way a run's as_of is read, aligned down to the minute so replays of one minute share their readings.
func AsOf(raw string, by auth.Principal, now time.Time) (time.Time, error) {
	if !by.Role.AtLeast(auth.RoleAdmin) {
		return time.Time{}, errAsOfRole
	}
	if strings.HasPrefix(raw, "now") {
		return time.Time{}, invalidf("as_of must be epoch milliseconds or an RFC 3339 time")
	}
	at, err := spec.ResolveTime(raw, now, false, spec.TimeOptions{})
	if err != nil {
		return time.Time{}, invalidf("as_of must be epoch milliseconds or an RFC 3339 time")
	}
	if at.After(now) {
		return time.Time{}, invalidf("as_of must not be in the future")
	}
	return at.UTC().Truncate(time.Minute), nil
}
