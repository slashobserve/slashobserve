package revisions

import (
	"strings"
	"testing"
)

func TestCleanContinueNote(t *testing.T) {
	ptr := func(s string) *string { return &s }
	cases := []struct {
		name string
		note *string
		want string
		ok   bool
	}{
		{"absent note is no note", nil, "", true},
		{"blank note is invalid", ptr("  \n\t "), "", false},
		{"a zero-width note is invalid", ptr("\u200b"), "", false},
		{"empty note is invalid", ptr(""), "", false},
		{"surrounding space is trimmed", ptr("  use the pod label \n"), "use the pod label", true},
		{"4000 characters pass", ptr(strings.Repeat("a", 4000)), strings.Repeat("a", 4000), true},
		{"4001 characters fail", ptr(strings.Repeat("a", 4001)), "", false},
		{"4000 astral characters pass", ptr(strings.Repeat("\U0001F600", 4000)), strings.Repeat("\U0001F600", 4000), true},
		{"a control character fails", ptr("keep\x07going"), "", false},
		{"a bidirectional override fails", ptr("keep\u202egoing"), "", false},
		{"newlines and tabs are allowed", ptr("a\n\tb"), "a\n\tb", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := CheckContinueNote(c.note)
			if got != c.want || (err == nil) != c.ok {
				t.Fatalf("CheckContinueNote = (%q, %v), want (%q, ok %v)", got, err, c.want, c.ok)
			}
		})
	}
}

func TestExtraCallsAreBetweenOneAndTheMaximum(t *testing.T) {
	for _, tc := range []struct {
		in   *int
		want int
		ok   bool
	}{{nil, 0, true}, {new(1), 1, true}, {new(MaxExtraCalls), MaxExtraCalls, true}, {new(0), 0, false}, {new(MaxExtraCalls + 1), 0, false}} {
		got, err := continueRequest{ExtraCalls: tc.in}.extraCalls()
		if got != tc.want || (err == nil) != tc.ok {
			t.Errorf("extra_calls %v = %d, %v", tc.in, got, err)
		}
	}
}

func TestCheckShareNote(t *testing.T) {
	ptr := func(s string) *string { return &s }
	cases := []struct {
		name string
		note *string
		want string
		ok   bool
	}{
		{"absent note is no note", nil, "", true},
		{"empty note is invalid", ptr(""), "", false},
		{"surrounding space is trimmed", ptr("  the cause of the page "), "the cause of the page", true},
		{"500 characters pass", ptr(strings.Repeat("a", MaxShareNoteRunes)), strings.Repeat("a", MaxShareNoteRunes), true},
		{"501 characters fail", ptr(strings.Repeat("a", MaxShareNoteRunes+1)), "", false},
		{"a line break fails", ptr("one\ntwo"), "", false},
		{"a bidirectional override fails", ptr("keep\u202egoing"), "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := CheckShareNote(c.note)
			if (err == nil) != c.ok || got != c.want {
				t.Fatalf("CheckShareNote = %q, %v; want %q, ok %v", got, err, c.want, c.ok)
			}
		})
	}
}
