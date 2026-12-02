package ratelimit

import (
	"net/netip"
	"strconv"
	"testing"
	"time"
)

func TestWindowRefusesPastTheLimitAndResetsWithTheWindow(t *testing.T) {
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	w := New(30, time.Minute, nil)
	w.now = func() time.Time { return now }
	for i := 1; i <= 30; i++ {
		if !w.Allow("") {
			t.Fatalf("request %d refused", i)
		}
	}
	if w.Allow("") {
		t.Fatal("the 31st request in a minute was allowed")
	}
	if got := w.RetryAfterSeconds(); got != 60 {
		t.Fatalf("retry after %d, want 60", got)
	}
	now = now.Add(20 * time.Second)
	if got := w.RetryAfterSeconds(); got != 40 {
		t.Fatalf("retry after %d, want 40", got)
	}
	now = now.Add(40 * time.Second)
	if !w.Allow("") {
		t.Fatal("the first request of the next minute was refused")
	}
}

func TestWindowKeysAreIndependent(t *testing.T) {
	w := New(1, time.Minute, nil)
	if !w.Allow("a") || w.Allow("a") {
		t.Fatal("key a should be allowed once")
	}
	if !w.Allow("b") {
		t.Fatal("key b was refused because of key a")
	}
}

func halve(total int) int { return (total + 1) / 2 }

func TestWindowAllowsOnlyItsShareOfTheTotal(t *testing.T) {
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	w := New(30, time.Minute, halve)
	w.now = func() time.Time { return now }
	if w.Limit() != 15 {
		t.Fatalf("limit %d, want 15", w.Limit())
	}
	for i := 1; i <= 15; i++ {
		if !w.Allow("") {
			t.Fatalf("request %d refused", i)
		}
	}
	if w.Allow("") {
		t.Fatal("request 16 was allowed with half the total")
	}
	now = now.Add(time.Minute)
	if !w.Allow("") {
		t.Fatal("the first request of the next minute was refused")
	}
}

func TestWindowHoldsAtMostMaxKeysAndPassesNewKeysWhenFull(t *testing.T) {
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	w := New(1, time.Minute, nil)
	w.now = func() time.Time { return now }
	w.maxKeys = 3
	for i := range 3 {
		if !w.Allow(strconv.Itoa(i)) {
			t.Fatalf("key %d refused", i)
		}
	}
	for range 5 {
		if !w.Allow("new") {
			t.Fatal("a new key was refused while the table was full")
		}
	}
	if len(w.counts) != 3 {
		t.Fatalf("%d keys held, want 3", len(w.counts))
	}
	if w.Allow("0") {
		t.Fatal("a counted key passed its limit while the table was full")
	}
	now = now.Add(time.Minute)
	if !w.Allow("new") || w.Allow("new") || len(w.counts) != 1 {
		t.Fatalf("after the window the table holds %d keys and the new key is not counted", len(w.counts))
	}
}

func TestGateRefusesOneClientBeforeItSpendsTheTotal(t *testing.T) {
	g := Gate{PerClient: New(2, time.Minute, nil), Total: New(5, time.Minute, nil)}
	for i := 1; i <= 2; i++ {
		if refused := g.Allow("a"); refused != nil {
			t.Fatalf("request %d of a refused", i)
		}
	}
	for range 10 {
		if refused := g.Allow("a"); refused != g.PerClient {
			t.Fatal("a past its own limit was not refused by its own limit")
		}
	}
	for _, client := range []string{"b", "b", "c"} {
		if refused := g.Allow(client); refused != nil {
			t.Fatalf("%s refused after a was refused alone", client)
		}
	}
	if refused := g.Allow("d"); refused != g.Total {
		t.Fatal("the request past the total was not refused by the total")
	}
}

func TestClientKeyGroupsAnIPv6NetworkAndKeepsIPv4Addresses(t *testing.T) {
	cases := map[string]string{
		"192.0.2.7":            "192.0.2.7",
		"::ffff:192.0.2.7":     "192.0.2.7",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff::1": "2001:db8:1:2::/64",
		"fe80::1%eth0":         "fe80::/64",
		"2001:db8:1:3:3:4:5:6": "2001:db8:1:3::/64",
	}
	for in, want := range cases {
		if got := ClientKey(netip.MustParseAddr(in)); got != want {
			t.Errorf("ClientKey(%s) = %s, want %s", in, got, want)
		}
	}
}
