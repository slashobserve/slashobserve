package revisions

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func TestTheDailySpendDayStartsAtMidnightUTC(t *testing.T) {
	kolkata := time.FixedZone("IST", 5*3600+1800)
	cases := []struct {
		now  time.Time
		want time.Time
	}{
		{time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC), time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)},
		{time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)},
		{time.Date(2026, 12, 3, 23, 59, 59, 0, time.UTC), time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)},
		{time.Date(2026, 12, 4, 2, 0, 0, 0, kolkata), time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)},
		{time.Date(2027, 1, 1, 0, 30, 0, 0, kolkata), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		if got := utcDayStart(c.now); !got.Equal(c.want) || got.Location() != time.UTC {
			t.Errorf("utcDayStart(%v) = %v, want %v", c.now, got, c.want)
		}
	}
}

func TestOnlyTheBuiltInAgentsFirstClaimChecksTheDailySpend(t *testing.T) {
	builtin := Claimant{Kind: AssignBuiltin, ID: "server-1"}
	grant := Claimant{Kind: AssignGrant, ID: "grant-1"}
	first := dbsqlc.AgentRequest{AssignedKind: string(AssignBuiltin), ClaimEpoch: 1}
	handedBack := first
	handedBack.ClaimEpoch = 2
	connected := dbsqlc.AgentRequest{AssignedKind: string(AssignGrant), AssignedID: pgtype.UUID{Bytes: [16]byte{7}, Valid: true}, ClaimEpoch: 1}
	cases := []struct {
		name string
		c    Claimant
		row  dbsqlc.AgentRequest
		want bool
	}{
		{"the built-in agent's first claim", builtin, first, true},
		{"a run handed back after a lost lease", builtin, handedBack, false},
		{"a connected agent's run", grant, connected, false},
	}
	for _, c := range cases {
		if got := checksDailySpend(c.c, c.row); got != c.want {
			t.Errorf("%s: checksDailySpend = %v, want %v", c.name, got, c.want)
		}
	}
	limited := &Service{dailyMaxCostUSD: 5}
	if limit, ok := limited.DailySpendLimit(); !ok || limit != 5 {
		t.Fatalf("DailySpendLimit = %v, %v", limit, ok)
	}
	if _, ok := (&Service{}).DailySpendLimit(); ok {
		t.Fatal("an unset limit reads as set")
	}
}
