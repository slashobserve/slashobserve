package cli

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	rerunNewID   = "99999999-2222-3333-4444-555555555555"
	queuedRerun  = `{"request":{"id":"` + rerunNewID + `","status":"queued","state":"queued","steps":[]}}`
	scopedChatID = "77777777-2222-3333-4444-555555555555"
)

func TestChatsScopeSendsTheWholeScope(t *testing.T) {
	const reply = `{"id":"` + scopedChatID + `","scope":{"from":"now-6h","to":"now","time_zone":null,"as_of":null,"datasource_uids":["prom","loki"],"services":["checkout"]}}`
	cases := []struct {
		name string
		args []string
		body string
	}{
		{"window and names", []string{"--from", "now-6h", "--to", "now", "--datasource", "prom", "--datasource", " loki ", "--service", "checkout"}, `{"datasource_uids":["prom","loki"],"from":"now-6h","services":["checkout"],"to":"now"}`},
		{"time zone and replay", []string{"--time-zone", "Asia/Kolkata", "--as-of", "2026-11-20T10:30:00Z"}, `{"as_of":"2026-11-20T10:30:00Z","time_zone":"Asia/Kolkata"}`},
		{"clear", []string{"--clear"}, `{}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"chats", "scope", scopedChatID}, tc.args...)
			call, stdout, stderr, code := runAgainst(t, http.StatusOK, reply, args...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if call.method != http.MethodPut || call.path != "/api/v1/chats/"+scopedChatID+"/scope" || call.body != tc.body {
				t.Fatalf("got %+v", call)
			}
			if !strings.Contains(stdout, "Set the scope of chat "+scopedChatID) || !strings.Contains(stdout, "prom, loki") {
				t.Fatalf("stdout %q", stdout)
			}
		})
	}
	_, stdout, _, _ := runAgainst(t, http.StatusOK, `{"id":"`+scopedChatID+`","scope":null}`, "chats", "scope", scopedChatID, "--clear")
	if strings.TrimSpace(stdout) != "Cleared the scope of chat "+scopedChatID {
		t.Fatalf("cleared stdout %q", stdout)
	}
}

func TestChatsScopeRefusesAnIncompleteScopeBeforeCalling(t *testing.T) {
	many := make([]string, 0, 42)
	for range 21 {
		many = append(many, "--datasource", "prom")
	}
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"nothing":            {nil, "name the scope"},
		"clear and a window": {[]string{"--clear", "--from", "now-1h", "--to", "now"}, "--clear takes no other flag"},
		"half a window":      {[]string{"--from", "now-1h"}, "--from and --to go together"},
		"an empty service":   {[]string{"--service", " "}, "--service must not be empty"},
		"too many sources":   {many, "--datasource takes at most 20 values"},
	} {
		t.Run(name, func(t *testing.T) {
			args := append([]string{"chats", "scope", scopedChatID}, tc.args...)
			call, _, stderr, code := runAgainst(t, http.StatusOK, `{}`, args...)
			if code != 2 || call.method != "" || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d, stderr %q, call %+v", code, stderr, call)
			}
		})
	}
}

func TestRerunSendsOnlyWhatChanges(t *testing.T) {
	cases := []struct {
		name string
		args []string
		body string
	}{
		{"window", []string{"--from", "now-24h", "--to", "now"}, `{"from":"now-24h","to":"now"}`},
		{"live clock", []string{"--live"}, `{"as_of":null}`},
		{"replay time", []string{"--as-of", "2026-11-20T10:30:00Z"}, `{"as_of":"2026-11-20T10:30:00Z"}`},
		{"time zone", []string{"--time-zone", "Asia/Kolkata"}, `{"time_zone":"Asia/Kolkata"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"rerun", stoppedID, "--no-wait"}, tc.args...)
			call, stdout, stderr, code := runAgainst(t, http.StatusAccepted, queuedRerun, args...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if call.method != http.MethodPost || call.path != "/api/v1/observe/"+stoppedID+"/rerun" || call.body != tc.body {
				t.Fatalf("got %+v", call)
			}
			if strings.TrimSpace(stdout) != rerunNewID {
				t.Fatalf("stdout %q", stdout)
			}
		})
	}
}

func TestRerunRefusesAReRunThatChangesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"nothing":           {nil, "a re-run changes something"},
		"live and a replay": {[]string{"--live", "--as-of", "2026-11-20T10:30:00Z"}, "--live excludes --as-of"},
		"half a window":     {[]string{"--to", "now"}, "--from and --to go together"},
	} {
		t.Run(name, func(t *testing.T) {
			args := append([]string{"rerun", stoppedID}, tc.args...)
			call, _, stderr, code := runAgainst(t, http.StatusAccepted, queuedRerun, args...)
			if code != 2 || call.method != "" || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d, stderr %q, call %+v", code, stderr, call)
			}
		})
	}
}

func TestChatControlErrorLines(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		status int
		reply  string
		want   string
	}{
		{"rerun refused", []string{"rerun", stoppedID, "--live"}, 409, `{"error":"x","code":"invalid_transition","state":"running","allowed_actions":["cancel"]}`, "request " + stoppedID + " cannot be re-run"},
		{"rerun replay needs an Admin", []string{"rerun", stoppedID, "--as-of", "1700000000000"}, 403, `{"error":"x","code":"forbidden_role"}`, "a replay time needs the Admin role"},
		{"rerun of someone else's", []string{"rerun", stoppedID, "--live"}, 403, `{"error":"x","code":"forbidden"}`, "only the person who made request " + stoppedID + " can re-run it"},
		{"conclude refused", []string{"conclude", stoppedID}, 409, `{"error":"x","code":"not_concludable","state":"running","allowed_actions":[],"reason":"not_investigation"}`, "is not a running investigation or one stopped at its call budget, so it cannot be asked to conclude (it is Running, reason not_investigation)"},
		{"resume refused", []string{"resume", stoppedID}, 409, `{"error":"x","code":"not_continuable","state":"failed","allowed_actions":[],"reason":"failure_code"}`, "cannot be resumed"},
		{"continue an unfinished investigation", []string{"continue", stoppedID}, 409, `{"error":"x","code":"not_continuable","state":"failed","allowed_actions":[],"reason":"investigation"}`, "did not stop at its model-call budget"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, stderr, code := runAgainst(t, tc.status, tc.reply, tc.args...)
			if code != 1 || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d, stderr %q, want %q", code, stderr, tc.want)
			}
		})
	}
}

func TestConcludePostsAndPrintsTheRequest(t *testing.T) {
	reply := `{"request":{"id":"` + stoppedID + `","status":"running","state":"running","investigation":true,"steps":[]}}`
	call, stdout, stderr, code := runAgainst(t, http.StatusOK, reply, "conclude", stoppedID)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if call.method != http.MethodPost || call.path != "/api/v1/observe/"+stoppedID+"/conclude" || call.body != "" {
		t.Fatalf("got %+v", call)
	}
	if !strings.Contains(stdout, stoppedID) {
		t.Fatalf("stdout %q", stdout)
	}
}

func TestResumeAndContinueSendTheirBody(t *testing.T) {
	cases := []struct {
		name, path, body string
		args             []string
	}{
		{"resume", "resume", "", []string{"resume", stoppedID, "--no-wait"}},
		{"resume with a note", "resume", `{"note":"check the cache"}`, []string{"resume", stoppedID, "--no-wait", "--note", "check the cache"}},
		{"continue with more calls", "continue", `{"extra_calls":5}`, []string{"continue", stoppedID, "--no-wait", "--extra-calls", "5"}},
		{"continue with a note and calls", "continue", `{"extra_calls":20,"note":"go on"}`, []string{"continue", stoppedID, "--no-wait", "--note", "go on", "--extra-calls", "20"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call, stdout, stderr, code := runAgainst(t, http.StatusCreated, queuedRerun, tc.args...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if call.method != http.MethodPost || call.path != "/api/v1/observe/"+stoppedID+"/"+tc.path || call.body != tc.body {
				t.Fatalf("got %+v", call)
			}
			if strings.TrimSpace(stdout) != rerunNewID {
				t.Fatalf("stdout %q", stdout)
			}
		})
	}
	for _, calls := range []string{"0", "21"} {
		call, _, stderr, code := runAgainst(t, http.StatusCreated, queuedRerun, "continue", stoppedID, "--extra-calls", calls)
		if code != 2 || call.method != "" || !strings.Contains(stderr, "--extra-calls must be 1 to 20") {
			t.Fatalf("--extra-calls %s: exit %d, stderr %q, call %+v", calls, code, stderr, call)
		}
	}
}

func TestShareAnswerIntoAnObservation(t *testing.T) {
	const shared = `{"thread_id":"` + sharedThreadID + `","message_id":"` + sharedThreadID + `","replayed":false}`
	call, _, stderr, code := runAgainst(t, http.StatusCreated, shared, "share-answer", stoppedID, "--observation", scopedChatID)
	if code != 0 || call.body != `{"observation_id":"`+scopedChatID+`"}` {
		t.Fatalf("exit %d, stderr %q, call %+v", code, stderr, call)
	}
	call, _, stderr, code = runAgainst(t, http.StatusCreated, shared, "share-answer", stoppedID, "--observation", scopedChatID, "--thread", sharedThreadID)
	if code != 2 || call.method != "" || !strings.Contains(stderr, "--thread excludes --observation") {
		t.Fatalf("both targets: exit %d, stderr %q, call %+v", code, stderr, call)
	}
}

func TestShareAnswerPreviewReadsAndPrintsWhatWouldBeShared(t *testing.T) {
	const preview = `{"run_id":"` + stoppedID + `","finding_id":"` + stoppedID + `","question":"why did errors rise","from":"2026-11-20T09:00:00Z","to":"2026-11-20T10:00:00Z","as_of":null,` +
		`"target":{"kind":"observation","id":"` + scopedChatID + `","thread_id":null,"new_thread":true,"on_the_page":false},` +
		`"shared":{"title":"Checkout errors rose after the deploy","lead":"x","claims":[{}],"evidence":[{"id":"evidence-1","title":"Errors by pod","datasources":["prom"],"from":"2026-11-20T09:00:00Z","to":"2026-11-20T10:00:00Z"}],"checked":["prom"],"not_checked":[]},` +
		`"not_shared":["chat","steps"],"restricted":{"code":"restricted_content","run_read":false,"datasources":["audit"],"evidence":["evidence-1"],"refused":true,"readers_without_access":2}}`
	var method, path, query string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, query = r.Method, r.URL.Path, r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, preview)
	}))
	t.Cleanup(server.Close)
	var stdout, stderr bytes.Buffer
	code := Main([]string{"--server", server.URL, "--token", "k", "share-answer", stoppedID, "--preview", "--observation", scopedChatID}, IO{In: strings.NewReader(""), Out: &stdout, Err: &stderr}, "test")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if method != http.MethodGet || path != "/api/v1/observe/"+stoppedID+"/share-preview" || query != "observation_id="+scopedChatID {
		t.Fatalf("called %s %s?%s", method, path, query)
	}
	for _, want := range []string{"why did errors rise", "observation " + scopedChatID + ", in a new thread", "evidence-1", "chat, steps", "would be refused with restricted_content"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout.String())
		}
	}
}

func TestPromptAndInvestigateTakeTheScope(t *testing.T) {
	got, err := promptOptions{window: windowFlags{from: "now-6h", to: "now"}, scope: scopeFlags{datasources: []string{"prom"}, services: []string{"checkout", "cart"}}}.payload("what changed")
	if err != nil {
		t.Fatal(err)
	}
	if got["from"] != "now-6h" || got["to"] != "now" || fmt.Sprint(got["datasource_uids"]) != "[prom]" || fmt.Sprint(got["services"]) != "[checkout cart]" {
		t.Fatalf("prompt payload %v", got)
	}
	if _, err := (promptOptions{dashboard: repairID, window: windowFlags{from: "now-6h", to: "now"}}).payload("x"); err == nil || !strings.Contains(err.Error(), "leave out --dashboard") {
		t.Fatalf("a window with --dashboard: %v", err)
	}
	if _, err := (promptOptions{window: windowFlags{to: "now"}}).payload("x"); err == nil {
		t.Fatal("half a window was accepted")
	}
	inv, err := investigatePayload([]string{"why"}, investigateOptions{scope: scopeFlags{datasources: []string{"loki"}}, timeout: time.Hour})
	if err != nil || fmt.Sprint(inv["datasource_uids"]) != "[loki]" || inv["services"] != nil {
		t.Fatalf("investigate payload %v, err %v", inv, err)
	}
}
