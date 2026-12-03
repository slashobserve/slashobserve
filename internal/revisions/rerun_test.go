package revisions

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func rerunFixture(now time.Time) dbsqlc.AgentRequest {
	scope := Scope{From: "now-1h", To: "now", DatasourceUIDs: []string{"prom"}, Services: []string{"checkout"}}
	return dbsqlc.AgentRequest{
		ID:          pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
		ContextFrom: pgtype.Timestamptz{Time: now.Add(-25 * time.Hour), Valid: true},
		ContextTo:   pgtype.Timestamptz{Time: now.Add(-24 * time.Hour), Valid: true},
		TimeZone:    pgtype.Text{String: "Europe/Paris", Valid: true},
		Scope:       encodeScope(scope),
	}
}

func TestARerunResolvesItsNewWindowAndKeepsWhatItDoesNotChange(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	viewer := auth.Principal{Kind: auth.KindUser, ID: "v", Role: auth.RoleViewer}
	row := rerunFixture(now)
	from, to := "now-6h", "now"
	got, err := rerunRow(row, viewer, RerunParams{From: &from, To: &to}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !got.ContextFrom.Time.Equal(now.Add(-6*time.Hour)) || !got.ContextTo.Time.Equal(now) {
		t.Fatalf("window = %v to %v", got.ContextFrom.Time, got.ContextTo.Time)
	}
	scope := RunScopeOf(got)
	if scope.From != from || scope.To != to || scope.TimeZone != "Europe/Paris" || scope.AsOf != nil {
		t.Fatalf("scope = %+v", scope)
	}
	if len(scope.DatasourceUIDs) != 1 || scope.DatasourceUIDs[0] != "prom" || len(scope.Services) != 1 || scope.Services[0] != "checkout" {
		t.Fatalf("the re-run lost the datasources or services: %+v", scope)
	}
	if got.RerunOf != row.ID {
		t.Fatalf("rerun_of = %v, want the original", got.RerunOf)
	}
	again, err := rerunRow(got, viewer, RerunParams{From: &from, To: &to}, now)
	if err != nil {
		t.Fatal(err)
	}
	if again.RerunOf != row.ID {
		t.Fatalf("a re-run of a re-run names %v, want the question's first request", again.RerunOf)
	}
	zone := "Asia/Kolkata"
	zoned, err := rerunRow(row, viewer, RerunParams{TimeZone: &zone}, now)
	if err != nil {
		t.Fatal(err)
	}
	if s := RunScopeOf(zoned); s.From != "now-1h" || s.TimeZone != zone || !zoned.ContextTo.Time.Equal(now) {
		t.Fatalf("a time zone re-run = %+v, window to %v", s, zoned.ContextTo.Time)
	}
}

func TestARerunTakesTheOriginalWindowAsEpochsWhenItsScopeHasNone(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	admin := auth.Principal{Kind: auth.KindUser, ID: "a", Role: auth.RoleAdmin}
	row := rerunFixture(now)
	row.Scope = nil
	at := strconv.FormatInt(now.Add(-time.Hour).UnixMilli(), 10)
	got, err := rerunRow(row, admin, RerunParams{AsOf: &at}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !got.ContextFrom.Time.Equal(row.ContextFrom.Time) || !got.ContextTo.Time.Equal(row.ContextTo.Time) {
		t.Fatalf("window = %v to %v, want the original's", got.ContextFrom.Time, got.ContextTo.Time)
	}
	if !got.AsOf.Valid || !got.AsOf.Time.Equal(now.Add(-time.Hour)) {
		t.Fatalf("as_of = %+v", got.AsOf)
	}
}

func TestARerunRefusesWhatARequestWouldRefuse(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	viewer := auth.Principal{Kind: auth.KindUser, ID: "v", Role: auth.RoleViewer}
	row := rerunFixture(now)
	replayed := row
	replayed.AsOf = pgtype.Timestamptz{Time: now.Add(-time.Hour), Valid: true}
	at := strconv.FormatInt(now.Add(-time.Hour).UnixMilli(), 10)
	long, backwards, from, to := "now-500d", "now-2h", "now-1h", "now"
	zone := "Asia/Kolkata"
	cases := []struct {
		name      string
		row       dbsqlc.AgentRequest
		params    RerunParams
		forbidden bool
	}{
		{"a body that changes nothing", row, RerunParams{}, false},
		{"as_of from someone who is not an Admin", row, RerunParams{AsOf: &at}, true},
		{"keeping an as_of someone who is not an Admin may not set", replayed, RerunParams{TimeZone: &zone}, true},
		{"a window over 400 days", row, RerunParams{From: &long, To: &to}, false},
		{"a window that ends before it starts", row, RerunParams{From: &to, To: &backwards}, false},
		{"half a window", row, RerunParams{From: &from}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := rerunRow(c.row, viewer, c.params, now)
			var refused *StartError
			if c.forbidden && !errors.Is(err, ErrForbidden) || !c.forbidden && !errors.As(err, &refused) {
				t.Fatalf("err = %v", err)
			}
		})
	}
	clearing, err := rerunRow(replayed, viewer, RerunParams{ClearAsOf: true}, now)
	if err != nil || clearing.AsOf.Valid {
		t.Fatalf("clearing as_of = %+v, %v", clearing.AsOf, err)
	}
}
