package livetext

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/logtest"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(15 * time.Second)
	for !cond() {
		select {
		case <-tick.C:
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func payload(t *testing.T, run string, attempt int, text string) string {
	t.Helper()
	p, err := encode(message{Run: run, Attempt: attempt, Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func memoryStore() *Store {
	return New(nil, nil, slog.New(slog.DiscardHandler))
}

func TestAppendedTextReachesEveryListeningServerCleanedAndInChunks(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	ctx, cancel := context.WithCancel(t.Context())
	listening := make(chan struct{})
	var once sync.Once
	writer := New(d.DB, nil, slog.New(slog.DiscardHandler))
	reader := New(d.DB, func(ctx context.Context, channel string, onListening func(), handle func(string)) error {
		return d.Listen(ctx, channel, func() { onListening(); once.Do(func() { close(listening) }) }, handle)
	}, slog.New(slog.DiscardHandler))
	done := make(chan struct{})
	go func() {
		defer close(done)
		reader.Run(ctx)
	}()
	defer func() { cancel(); <-done }()
	<-listening

	long := strings.Repeat("é", maxChunkBytes)
	if err := writer.Append(t.Context(), "run-1", 1, "a\x00b\x07\nc\t<d>&\xff"+long); err != nil {
		t.Fatal(err)
	}
	want := "ab\nc\t<d>&" + long
	want = want[len(want)-len(tail(want)):]
	eventually(t, "the text", func() bool {
		got, ok := reader.Text("run-1", 1)
		return ok && got == want
	})
	if _, ok := reader.Text("run-1", 2); ok {
		t.Error("another attempt has text")
	}
	if _, ok := writer.Text("run-1", 1); ok {
		t.Error("a store that does not listen kept text")
	}
}

func TestAnAppendFailsWhenItCannotNotify(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	d.Close()
	if err := New(d.DB, nil, nil).Append(t.Context(), "run-1", 1, "text"); err == nil || !strings.HasPrefix(err.Error(), "notify live text: ") {
		t.Errorf("err = %v", err)
	}
	if err := New(d.DB, nil, nil).Append(t.Context(), "run-1", 1, "\x00"); err != nil {
		t.Errorf("empty text after cleaning = %v, want no notify", err)
	}
}

func TestAttemptsReplaceOrExtendTheKeptText(t *testing.T) {
	t.Parallel()
	s := memoryStore()
	s.apply(payload(t, "r", 2, "one "))
	s.apply(payload(t, "r", 2, "two"))
	s.apply(payload(t, "r", 1, "stale"))
	if got, _ := s.Text("r", 2); got != "one two" {
		t.Errorf("same attempt = %q", got)
	}
	s.apply(payload(t, "r", 3, "fresh"))
	if got, ok := s.Text("r", 3); !ok || got != "fresh" {
		t.Errorf("newer attempt = %q, %v", got, ok)
	}
	if _, ok := s.Text("r", 2); ok {
		t.Error("the replaced attempt still answers")
	}
	s.apply(payload(t, "r", 3, strings.Repeat("x", MaxRunes)))
	if got, _ := s.Text("r", 3); len(got) != MaxRunes || strings.Contains(got, "fresh") {
		t.Errorf("text over MaxRunes keeps %d runes", len(got))
	}
	for _, bad := range []string{"not json", `{"attempt":1,"text":"x"}`} {
		s.apply(bad)
	}
	if len(s.runs) != 1 {
		t.Errorf("bad payloads were kept: %v", s.runs)
	}
}

func TestKeptTextExpiresAndTheOldestRunMakesRoom(t *testing.T) {
	t.Parallel()
	s := memoryStore()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	for i := range maxEntries {
		now = now.Add(time.Millisecond)
		s.apply(payload(t, fmt.Sprint("run-", i), 1, "x"))
	}
	s.apply(payload(t, "run-new", 1, "x"))
	if _, ok := s.Text("run-0", 1); ok {
		t.Error("the oldest run was not dropped")
	}
	if _, ok := s.Text("run-1", 1); !ok || len(s.runs) != maxEntries {
		t.Errorf("kept %d runs, want %d with run-1", len(s.runs), maxEntries)
	}
	now = now.Add(entryTTL - time.Millisecond)
	s.apply(payload(t, "run-last", 1, "x"))
	for id := range s.runs {
		if id != "run-1023" && id != "run-new" && id != "run-last" {
			t.Errorf("run %s outlived the TTL", id)
		}
	}
}

func TestAFailingListenerIsRetriedWithBackoff(t *testing.T) {
	t.Parallel()
	logger, logs := logtest.New()
	ctx, cancel := context.WithCancel(t.Context())
	calls := 0
	s := New(nil, func(ctx context.Context, _ string, onListening func(), _ func(string)) error {
		calls++
		switch calls {
		case 1:
			onListening()
			return errors.New("connection reset")
		default:
			cancel()
			<-ctx.Done()
			return ctx.Err()
		}
	}, logger)
	s.Run(ctx)
	if calls != 2 {
		t.Errorf("listener calls = %d, want 2", calls)
	}
	logs.AssertSafeFailure(t, logs.Find(t, "live text listener failed"), "live_text_listener_failed", "connection reset")
}

func TestRunStopsDuringTheBackoff(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	s := New(nil, func(context.Context, string, func(), func(string)) error {
		cancel()
		return errors.New("boom")
	}, slog.New(slog.DiscardHandler))
	s.Run(ctx)
	s = New(nil, func(context.Context, string, func(), func(string)) error { return errors.New("boom") }, slog.New(slog.DiscardHandler))
	ctx, cancel = context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); s.Run(ctx) }()
	cancel()
	<-done
}
