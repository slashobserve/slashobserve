package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const testFolder = "99999999-8888-7777-6666-555555555555"

func activityJSON(seq int, kind, label, at, data string) string {
	return fmt.Sprintf(`{"seq":%d,"type":%q,"target":{"kind":"dashboard","id":%q},"dashboard_id":%q,"folder_id":null,"actor":{"kind":"user","id":"u1","name":"Sam","origin":"web","client":null,"run_id":null,"label":%q},"data":%s,"created_at":%q}`,
		seq, kind, testDashboard, testDashboard, label, data, at)
}

type activityFake struct {
	server *httptest.Server
	mu     sync.Mutex

	page     string
	streams  []func(w http.ResponseWriter, r *http.Request)
	list     []recordedRequest
	opened   []string
	accepted []string
}

func newActivityFake(t *testing.T, page string, streams ...func(w http.ResponseWriter, r *http.Request)) *activityFake {
	t.Helper()
	f := &activityFake{page: page, streams: streams}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/activity":
			f.list = append(f.list, recordedRequest{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery})
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, f.page)
		case "/api/v1/activity/stream":
			n := len(f.opened)
			f.opened = append(f.opened, r.Header.Get("Last-Event-ID"))
			f.accepted = append(f.accepted, r.Header.Get("Accept"))
			if n < len(f.streams) {
				f.streams[n](w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":"stop","code":"stop_here"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *activityFake) run(args ...string) (string, string, int) {
	return runCLI(append([]string{"--server", f.server.URL, "--token", "k"}, args...)...)
}

func sendFrames(frames string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, frames)
	}
}

func status(code int) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = io.WriteString(w, `{"error":"try later","code":"too_many_streams"}`)
	}
}

func activityFrame(seq int, kind, label, at, data string) string {
	return fmt.Sprintf("id: %d\nevent: activity\ndata: %s\n\n", seq, activityJSON(seq, kind, label, at, data))
}

func twoEventPage() string {
	newest := activityJSON(12, "dashboard.version_created", "Sam", "2026-11-01T10:05:09Z", `{"version":12,"title":"Checkout","summary":"x"}`)
	oldest := activityJSON(11, "run.failed", "Observe Agent for Sam", "2026-11-01T10:00:00Z", `{"intent":"apply","failure_code":"no_progress"}`)
	return `{"activity":[` + newest + `,` + oldest + `],"next_cursor":null}`
}

func TestActivityPrintsTheNewestEventsOldestFirst(t *testing.T) {
	f := newActivityFake(t, twoEventPage())
	stdout, stderr, code := f.run("activity", "--dashboard", testDashboard, "--folder", testFolder, "--observation", testObservation, "--type", "run.failed", "--type", "dashboard.moved", "--since", "2026-11-01T00:00:00Z", "--limit", "5")
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	want := "2026-11-01T10:00:00Z  Observe Agent for Sam  run failed (no_progress)\n" +
		"2026-11-01T10:05:09Z  Sam  saved version 12 of \"Checkout\"\n"
	if stdout != want {
		t.Errorf("stdout %q, want %q", stdout, want)
	}
	if len(f.list) != 1 || f.list[0].method != http.MethodGet {
		t.Fatalf("requests %+v", f.list)
	}
	got, err := url.ParseQuery(f.list[0].query)
	if err != nil {
		t.Fatal(err)
	}
	wantQuery := url.Values{
		"dashboard_id": {testDashboard}, "folder_id": {testFolder}, "observation_id": {testObservation}, "type": {"run.failed", "dashboard.moved"},
		"since": {"2026-11-01T00:00:00Z"}, "limit": {"5"},
	}
	if got.Encode() != wantQuery.Encode() {
		t.Errorf("query %v, want %v", got, wantQuery)
	}
}

func TestActivityJSONPrintsTheServerBody(t *testing.T) {
	f := newActivityFake(t, twoEventPage())
	stdout, _, code := f.run("activity", "--json")
	if code != 0 || stdout != twoEventPage()+"\n" {
		t.Fatalf("exit %d, stdout %q", code, stdout)
	}
}

func TestActivityAsksForTwentyEventsAndNamesAnEmptyLog(t *testing.T) {
	f := newActivityFake(t, `{"activity":[],"next_cursor":null}`)
	stdout, stderr, code := f.run("activity")
	if code != 0 || stdout != "" || stderr != "No activity yet\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if len(f.list) != 1 || f.list[0].query != "limit=20" {
		t.Fatalf("requests %+v", f.list)
	}
}

func TestActivityRefusesBadFlagsBeforeAskingTheServer(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"limit zero", []string{"--limit", "0"}, "--limit must be 1 to 100"},
		{"limit too high", []string{"--limit", "101"}, "--limit must be 1 to 100"},
		{"dashboard", []string{"--dashboard", "nope"}, `"nope" is not a valid id`},
		{"folder", []string{"--folder", "nope"}, `"nope" is not a valid id`},
		{"observation", []string{"--observation", "nope"}, `"nope" is not a valid id`},
		{"since word", []string{"--since", "yesterday"}, `--since "yesterday" is not a duration`},
		{"since negative", []string{"--since", "-1h"}, `--since "-1h" is not a duration`},
		{"since zero", []string{"--since", "0s"}, `--since "0s" is not a duration`},
		{"argument", []string{"extra"}, `unexpected argument "extra"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newActivityFake(t, twoEventPage())
			stdout, stderr, code := f.run(append([]string{"activity"}, tc.args...)...)
			if code != 2 || stdout != "" || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if len(f.list) != 0 {
				t.Errorf("asked the server: %+v", f.list)
			}
		})
	}
}

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 11, 1, 10, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	cases := []struct{ raw, want string }{
		{"", ""},
		{"24h", "2026-10-31T04:30:00Z"},
		{"90m", "2026-11-01T03:00:00Z"},
		{"2026-11-01T12:00:00+02:00", "2026-11-01T12:00:00+02:00"},
	}
	for _, tc := range cases {
		got, err := parseTimeFlag("--since", tc.raw, now)
		if err != nil || got != tc.want {
			t.Errorf("parseTimeFlag(%q) = %q, %v, want %q", tc.raw, got, err, tc.want)
		}
	}
}

func TestActivityFiltersCarryTheActorAndTimeFilters(t *testing.T) {
	now := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	got, err := activityOptions{limit: 20, actor: "11111111-1111-4111-8111-111111111111", until: "1h", since: "24h"}.filters(now)
	if err != nil {
		t.Fatal(err)
	}
	want := url.Values{
		"actor_id": {"11111111-1111-4111-8111-111111111111"},
		"until":    {"2026-11-01T09:00:00Z"},
		"since":    {"2026-10-31T10:00:00Z"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("filters = %v, want %v", got, want)
	}
	for name, opts := range map[string]activityOptions{
		"until": {limit: 20, until: "soon"},
		"actor": {limit: 20, actor: "ada"},
	} {
		if _, err := opts.filters(now); err == nil {
			t.Errorf("%s: expected a usage error", name)
		}
	}
}

func TestDescribeCoversEveryEventType(t *testing.T) {
	cases := []struct {
		kind string
		data string
		want string
	}{
		{"dashboard.created", `{"version":1,"title":"Checkout"}`, `created "Checkout"`},
		{"dashboard.version_created", `{"version":12,"title":"Checkout"}`, `saved version 12 of "Checkout"`},
		{"dashboard.version_created", `{"version":12,"title":"Checkout","replaced_version":11}`, `saved version 12 of "Checkout" from its file, replacing version 11`},
		{"dashboard.restored", `{"version":13,"restored_from":9,"title":"Checkout"}`, `restored version 9 of "Checkout" as version 13`},
		{"dashboard.moved", `{"title":"Checkout"}`, `moved "Checkout"`},
		{"dashboard.deleted", `{"title":"Checkout"}`, `deleted "Checkout"`},
		{"dashboard.deleted", `{}`, `deleted a dashboard`},
		{"annotation.created", `{"tags":["deploy","checkout"]}`, `added an annotation (deploy, checkout)`},
		{"annotation.created", `{"tags":[]}`, `added an annotation`},
		{"annotation.updated", `{"tags":["deploy"]}`, `edited an annotation (deploy)`},
		{"annotation.updated", `{"tags":[]}`, `edited an annotation`},
		{"annotation.deleted", `{}`, `deleted an annotation`},
		{"annotation.created", `{"title":"deploy v2 started","tags":["deploy"]}`, `added an annotation "deploy v2 started" (deploy)`},
		{"annotation.deleted", `{"title":"deploy v2 started","tags":[]}`, `deleted an annotation "deploy v2 started"`},
		{"finding.created", `{"title":"Slow pod"}`, `saved the finding "Slow pod"`},
		{"finding.pinned", `{"annotation_id":"a"}`, `pinned a finding`},
		{"finding.moved", `{"title":"Slow pod","from_folder_id":null,"to_folder_id":"f"}`, `moved the finding "Slow pod"`},
		{"saved_search.created", `{"title":"Errors","kind":"logs"}`, `saved the logs search "Errors"`},
		{"saved_search.created", `{"title":"Slow","kind":"traces"}`, `saved the trace search "Slow"`},
		{"saved_search.created", `{"title":"Request rate","kind":"metrics"}`, `saved the metrics search "Request rate"`},
		{"saved_search.updated", `{"title":"Errors v2","kind":"logs"}`, `renamed the saved search to "Errors v2"`},
		{"saved_search.updated", `{"title":"Errors","kind":"logs","changed":["title"]}`, `renamed the saved search to "Errors"`},
		{"saved_search.updated", `{"title":"Errors","kind":"logs","changed":["query","range"]}`, `changed the query, range of the saved search "Errors"`},
		{"saved_search.updated", `{"title":"Errors v2","kind":"logs","changed":["title","filters"]}`, `changed the filters of the saved search "Errors v2"`},
		{"saved_search.moved", `{"title":"Errors","kind":"logs","from_folder_id":"a","to_folder_id":"b"}`, `moved the saved search "Errors"`},
		{"saved_search.deleted", `{"title":"Errors","kind":"logs"}`, `deleted the saved search "Errors"`},
		{"run.queued", `{"intent":"apply"}`, `run queued`},
		{"run.started", `{"intent":"apply","attempt":1}`, `run started`},
		{"run.succeeded", `{"intent":"apply","result_version":4}`, `run succeeded (saved version 4)`},
		{"run.succeeded", `{"intent":"ask"}`, `run succeeded`},
		{"run.failed", `{"intent":"apply","failure_code":"no_progress"}`, `run failed (no_progress)`},
		{"run.failed", `{"intent":"apply"}`, `run failed`},
		{"run.canceled", `{"intent":"apply"}`, `run canceled`},
		{"run.canceling", `{"intent":"apply"}`, `run canceling`},
		{"run.released", `{"intent":"apply","attempt":2}`, `run released back to the queue`},
		{"run.kept", `{"intent":"apply","result_version":4}`, `kept the build of a stopped run as version 4`},
		{"run.kept", `{"intent":"apply"}`, `kept the build of a stopped run`},
		{"thread.opened", `{"object":{"kind":"finding","id":"f"}}`, `commented on a finding`},
		{"thread.opened", `{"object":{"kind":"dashboard","id":"d"},"version":3,"panel_id":"p1"}`, `commented on a dashboard`},
		{"thread.opened", `{"object":{"kind":"annotation","id":"a"}}`, `commented on an annotation`},
		{"thread.opened", `{"object":{"kind":"proposal","id":"p"}}`, `commented on a proposal`},
		{"thread.opened", `{}`, `commented on an object`},
		{"thread.replied", `{"object":{"kind":"finding","id":"f"},"message_id":"m"}`, `replied to a thread`},
		{"thread.edited", `{"object":{"kind":"finding","id":"f"},"message_id":"m"}`, `edited a comment`},
		{"thread.resolved", `{"object":{"kind":"dashboard","id":"d"}}`, `resolved a thread`},
		{"thread.resolved", `{"object":{"kind":"dashboard","id":"d"},"resolved_by_version":4}`, `resolved a thread (fixed by version 4)`},
		{"thread.reopened", `{"object":{"kind":"dashboard","id":"d"}}`, `reopened a thread`},
		{"thread.deleted", `{"object":{"kind":"dashboard","id":"d"}}`, `deleted a comment`},
		{"thread.mentioned", `{"mentioned":{"kind":"user","id":"u","name":"Ada"}}`, `mentioned Ada`},
		{"thread.mentioned", `{"mentioned":{"kind":"user","id":"u","name":"Ada\u202eevil"}}`, `mentioned Ada evil`},
		{"thread.mentioned", `{"mentioned":{"kind":"user","id":"u","name":""}}`, `mentioned someone`},
		{"thread.mentioned", `{"mentioned":{"kind":"agent","id":"observe","name":"observe"}}`, `mentioned @observe`},
		{"thread.archived", `{}`, `thread.archived`},
		{"proposal.opened", `{"title":"Rename the errors panel","revision":1,"base_version":3}`, `opened the proposal "Rename the errors panel"`},
		{"proposal.opened", `{}`, `opened a proposal`},
		{"proposal.updated", `{"title":"Rename the errors panel","revision":2}`, `updated the proposal "Rename the errors panel" (revision 2)`},
		{"proposal.merged", `{"title":"Rename the errors panel","revision":2,"version":6}`, `merged the proposal "Rename the errors panel" as version 6`},
		{"proposal.merged", `{"title":"Rename the errors panel","revision":2,"version":null}`, `merged the proposal "Rename the errors panel", already in the dashboard`},
		{"proposal.discarded", `{"title":"Evil\u001b[31m","revision":1}`, `discarded the proposal "Evil [31m"`},
		{"dashboard.created", `{"title":"Evil\u001b[31m"}`, `created "Evil [31m"`},
		{"user.role_changed", `{"name":"Bob","from_role":"viewer","to_role":"editor","manual":true}`, `changed the role of Bob from viewer to editor`},
		{"user.role_changed", `{"name":"Bob","from_role":"editor","to_role":"viewer","manual":false}`, `cleared the role override of Bob; the role is now viewer (was editor)`},
		{"user.role_changed", `{"name":"Bob","from_role":"editor","to_role":"admin","manual":false,"source":"group"}`, `had the role of Bob changed from editor to admin by the sign-in policy (group)`},
		{"user.signed_out_everywhere", `{"name":"Bob","sessions":2,"grants":1}`, `signed Bob out everywhere (2 sessions, 1 connected agents)`},
		{"user.invited", `{"email":"bob@example.com","role":"editor"}`, `invited bob@example.com as editor`},
		{"user.invite_updated", `{"email":"bob@example.com","role":{"from":"editor","to":"viewer"}}`, `changed the invite of bob@example.com: role editor to viewer`},
		{"user.invite_withdrawn", `{"email":"bob@example.com"}`, `withdrew the invite of bob@example.com`},
		{"user.deactivated", `{"name":"Bob","sessions":2,"grants":1}`, `deactivated Bob (2 sessions, 1 connected agents)`},
		{"user.reactivated", `{"name":"Bob"}`, `reactivated Bob`},
		{"user.removed", `{"name":"Evil\u001b[31m"}`, `removed Evil [31m`},
		{"service_account.created", `{"name":"ci","role":"viewer","takes_runs":false}`, `created the service account "ci" (viewer)`},
		{"service_account.deleted", `{"name":"ci"}`, `deleted the service account "ci"`},
		{"service_account.updated", `{"name":"ci","role":{"from":"viewer","to":"editor"},"takes_runs":{"from":false,"to":true}}`, `changed the service account "ci": role viewer to editor, takes runs false to true`},
		{"service_account.key_created", `{"name":"ci","key_id":"k","key_name":"laptop"}`, `created the key "laptop" for the service account "ci"`},
		{"service_account.key_revoked", `{"name":"ci","key_id":"k","key_name":"laptop"}`, `revoked the key "laptop" of the service account "ci"`},
		{"webhook.created", `{"name":"SIEM","host":"hooks.example.com","event_types":["user.role_changed"]}`, `created the webhook "SIEM" to hooks.example.com`},
		{"webhook.updated", `{"name":"SIEM","host":"hooks.example.com","url_changed":true,"changes":{"enabled":{"from":false,"to":true},"event_types":{"from":["a.b"],"to":["a.b","c.d"]}}}`, `changed the webhook "SIEM": enabled false to true, event types 1 to 2 (address changed)`},
		{"webhook.secret_rotated", `{"name":"SIEM","host":"hooks.example.com"}`, `rotated the secret of the webhook "SIEM"`},
		{"webhook.deleted", `{"name":"SIEM","host":"hooks.example.com"}`, `deleted the webhook "SIEM"`},
		{"mcp_client.connected", `{"client":"Claude Code","person_name":"Bob","mode":"direct"}`, `connected the agent "Claude Code" for Bob`},
		{"mcp_client.disconnected", `{"client":"Claude Code","person_name":"Bob","reason":"admin"}`, `disconnected the agent "Claude Code" of Bob (admin)`},
		{"outbound_domain.added", `{"domain":"example.com"}`, `allowed the outbound domain example.com`},
		{"outbound_domain.removed", `{"domain":"example.com"}`, `removed the outbound domain example.com`},
		{"grafana_connection.created", `{"name":"Prod","host":"grafana.example.com"}`, `connected Grafana grafana.example.com as the connection "Prod"`},
		{"grafana_connection.updated", `{"name":"Prod","host":"grafana.example.com","token_changed":true,"changes":{"host":{"from":"old.example.com","to":"grafana.example.com"}}}`, `changed the Grafana connection "Prod": host old.example.com to grafana.example.com (token replaced)`},
		{"grafana_connection.deleted", `{"name":"Prod","host":"grafana.example.com"}`, `removed the Grafana connection "Prod"`},
		{"datasource.created", `{"uid":"metrics","type":"prometheus","name":"Metrics","host":"prom.example.com:9090"}`, `added the datasource "Metrics" at prom.example.com:9090`},
		{"datasource.updated", `{"uid":"metrics","name":"Prod","host":"prom2.example.com","credentials_changed":true,"address_changed":true,"settings_changed":true,"changes":{"host":{"from":"prom.example.com","to":"prom2.example.com"}}}`, `changed the datasource "Prod": host prom.example.com to prom2.example.com (credentials replaced, address changed, settings changed)`},
		{"datasource.audience_changed", `{"uid":"metrics","type":"prometheus","name":"Prod","host":"prom.example.com","from":"everyone","to":"admins"}`, `changed the audience of the datasource "Prod" from everyone to admins`},
		{"datasource.deleted", `{"uid":"metrics","name":"Metrics","host":"prom.example.com"}`, `deleted the datasource "Metrics"`},
		{"public_link.created", `{"object":{"kind":"dashboard","id":"d"},"title":"Checkout","prefix":"pub_abcdefgh"}`, `created a public link to the dashboard "Checkout"`},
		{"public_link.revoked", `{"object":{"kind":"observation","id":"o"},"title":"Slow checkout","prefix":"pub_abcdefgh"}`, `revoked a public link to the RCA "Slow checkout"`},
		{"public_link.revoked", `{"object":{"kind":"dashboard","id":"d"},"prefix":"pub_abcdefgh"}`, `revoked a public link to a dashboard`},
		{"access_request.opened", `{"object":{"kind":"dashboard","id":"d"},"title":"Checkout"}`, `asked for comment access to the dashboard "Checkout"`},
		{"access_request.opened", `{"object":{"kind":"observation","id":"o"},"title":""}`, `asked for comment access to an observation`},
		{"access_request.granted", `{"object":{"kind":"dashboard","id":"d"},"title":"Checkout","requested_by":{"kind":"user","id":"u","name":"Ada"}}`, `granted comment access to the dashboard "Checkout" asked for by Ada`},
		{"datasource_access.requested", `{"uid":"audit"}`, `asked Admins for read access to the datasource audit`},
		{"datasource_access.granted", `{"uid":"audit","name":"Audit","requested_by":{"id":"u","name":"Ada"}}`, `granted read access to the datasource "Audit" asked for by Ada; everyone can read it now`},
		{"datasource_access.declined", `{"uid":"audit","name":"Audit","requested_by":{"id":"u","name":"Ada"}}`, `declined read access to the datasource "Audit" asked for by Ada`},
	}
	for _, tc := range cases {
		event, err := decode[activityEvent]([]byte(activityJSON(1, tc.kind, "Sam", "2026-11-01T10:00:00Z", tc.data)))
		if err != nil {
			t.Fatal(err)
		}
		if got := describe(event); got != tc.want {
			t.Errorf("describe(%s %s) = %q, want %q", tc.kind, tc.data, got, tc.want)
		}
	}
}

func TestReadFrames(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  []sseFrame
	}{
		{"one frame", "id: 4\nevent: activity\ndata: {\"a\":1}\n\n", []sseFrame{{id: "4", event: "activity", data: `{"a":1}`}}},
		{"comments and pings are skipped", ": ping\n\nid: 4\n: inside\nevent: activity\ndata: x\n\n", []sseFrame{{id: "4", event: "activity", data: "x"}}},
		{"data lines join with a newline", "data: a\ndata: b\ndata:\ndata: c\n\n", []sseFrame{{data: "a\nb\n\nc"}}},
		{"retry shares the block of ready", "retry: 3000\nevent: ready\ndata: {}\n\n", []sseFrame{{event: "ready", data: "{}", retry: 3 * time.Second}}},
		{"a bad retry is ignored", "retry: soon\nevent: ready\ndata: {}\n\n", []sseFrame{{event: "ready", data: "{}"}}},
		{"carriage returns are dropped", "event: reset\r\ndata: {}\r\n\r\n", []sseFrame{{event: "reset", data: "{}"}}},
		{"no space after the colon", "event:activity\ndata:x\n\n", []sseFrame{{event: "activity", data: "x"}}},
		{"unknown fields are ignored", "x: 1\n\n", nil},
		{"an unfinished frame is dropped", "event: activity\ndata: x\n", nil},
		{"two frames", "data: 1\n\ndata: 2\n\n", []sseFrame{{data: "1"}, {data: "2"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got []sseFrame
			err := readFrames(strings.NewReader(tc.input), func(f sseFrame) error {
				got = append(got, f)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("frames %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestReadFramesStopsWhenTheHandlerFails(t *testing.T) {
	stop := fmt.Errorf("stop")
	calls := 0
	err := readFrames(strings.NewReader("data: 1\n\ndata: 2\n\n"), func(sseFrame) error {
		calls++
		return stop
	})
	if !errors.Is(err, stop) || calls != 1 {
		t.Fatalf("err %v after %d calls", err, calls)
	}
}

func TestActivityFollowPrintsFramesAndResumesFromTheLastOne(t *testing.T) {
	ready := "retry: 10\nevent: ready\ndata: {}\n\n"
	first := ready + ": ping\n\n" + activityFrame(13, "dashboard.moved", "Sam", "2026-11-01T10:06:00Z", `{"title":"Checkout"}`)
	second := ready + "event: reset\ndata: {}\n\n" + activityFrame(20, "run.canceled", "Observe Agent for Sam", "2026-11-01T10:07:00Z", `{"intent":"apply"}`)
	f := newActivityFake(t, twoEventPage(), sendFrames(first), status(http.StatusTooManyRequests), sendFrames(second))
	stdout, stderr, code := f.run("activity", "--follow", "--type", "run.canceled", "--limit", "7")
	if code != 1 || !strings.Contains(stderr, "stop (stop_here)") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	want := "2026-11-01T10:00:00Z  Observe Agent for Sam  run failed (no_progress)\n" +
		"2026-11-01T10:05:09Z  Sam  saved version 12 of \"Checkout\"\n" +
		"2026-11-01T10:06:00Z  Sam  moved \"Checkout\"\n" +
		"2026-11-01T10:07:00Z  Observe Agent for Sam  run canceled\n"
	if stdout != want {
		t.Errorf("stdout %q, want %q", stdout, want)
	}
	if !strings.Contains(stderr, "Some activity may have been missed.\n") {
		t.Errorf("stderr %q has no reset notice", stderr)
	}
	if fmt.Sprint(f.opened) != "[12 13 13 20]" {
		t.Errorf("Last-Event-ID sent %q", f.opened)
	}
	for _, accept := range f.accepted {
		if accept != "text/event-stream" {
			t.Errorf("Accept %q", accept)
		}
	}
	if len(f.list) != 1 || !strings.Contains(f.list[0].query, "limit=7") {
		t.Errorf("page requests %+v", f.list)
	}
}

func TestActivityFollowStartsFromTheBeginningWhenThePageIsEmpty(t *testing.T) {
	frames := "retry: 10\nevent: ready\ndata: {}\n\n" + activityFrame(5, "annotation.created", "Sam", "2026-11-01T10:00:00Z", `{"tags":["deploy"]}`)
	f := newActivityFake(t, `{"activity":[],"next_cursor":null}`, sendFrames(frames))
	stdout, _, code := f.run("activity", "--follow", "--json", "--dashboard", testDashboard, "--limit", "9")
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
	if want := activityJSON(5, "annotation.created", "Sam", "2026-11-01T10:00:00Z", `{"tags":["deploy"]}`) + "\n"; stdout != want {
		t.Errorf("stdout %q, want %q", stdout, want)
	}
	if fmt.Sprint(f.opened) != "[0 5]" {
		t.Errorf("Last-Event-ID sent %q", f.opened)
	}
}

func newFollower(t *testing.T, f *activityFake, stdout io.Writer) *sseFollower {
	t.Helper()
	base, err := url.Parse(f.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	c, err := (&app{version: "test"}).clientFor(base, "k")
	if err != nil {
		t.Fatal(err)
	}
	follower := newActivityFollower(c, url.Values{}, &output{out: stdout, err: io.Discard}, false)
	follower.retry = time.Millisecond
	return follower
}

func TestActivityFollowGivesUpAfterRepeatedServerFailures(t *testing.T) {
	f := newActivityFake(t, "", status(http.StatusServiceUnavailable), status(http.StatusServiceUnavailable), status(http.StatusServiceUnavailable), status(http.StatusServiceUnavailable))
	err := newFollower(t, f, io.Discard).run(t.Context())
	if err == nil || !isTransient(err) {
		t.Fatalf("run: %v", err)
	}
	if len(f.opened) != maxPollFailures {
		t.Errorf("opened %d streams, want %d", len(f.opened), maxPollFailures)
	}
}

func TestActivityFollowTreatsAnEmptyStreamAsAFailure(t *testing.T) {
	f := newActivityFake(t, "", sendFrames(""), sendFrames(""), sendFrames(""), sendFrames(""))
	err := newFollower(t, f, io.Discard).run(t.Context())
	if err == nil || !strings.Contains(err.Error(), "without sending anything") || len(f.opened) != maxPollFailures {
		t.Fatalf("run: %v after %d streams", err, len(f.opened))
	}
}

func TestActivityFollowReconnectsFromTheLastEventWhenTheStreamGoesSilent(t *testing.T) {
	silent := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "retry: 10\nevent: ready\ndata: {}\n\n"+activityFrame(7, "annotation.created", "Sam", "2026-11-01T10:00:00Z", `{"tags":["deploy"]}`))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
	f := newActivityFake(t, "", silent)
	var stdout strings.Builder
	follower := newFollower(t, f, &stdout)
	follower.idle = 50 * time.Millisecond

	err := follower.run(t.Context())

	if err == nil || !strings.Contains(err.Error(), "stop (stop_here)") {
		t.Fatalf("run: %v", err)
	}
	if fmt.Sprint(f.opened) != "[0 7]" {
		t.Errorf("Last-Event-ID sent %q", f.opened)
	}
	if want := "2026-11-01T10:00:00Z  Sam  added an annotation (deploy)\n"; stdout.String() != want {
		t.Errorf("stdout %q, want %q", stdout.String(), want)
	}
}

func TestActivityFollowReportsASilentStreamThatNeverSentAnything(t *testing.T) {
	silent := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
	f := newActivityFake(t, "", silent, silent, silent, silent)
	follower := newFollower(t, f, io.Discard)
	follower.idle = 20 * time.Millisecond

	err := follower.run(t.Context())

	if err == nil || !isTransient(err) || !strings.Contains(err.Error(), "sent nothing for 20ms") || len(f.opened) != maxPollFailures {
		t.Fatalf("run: %v after %d streams", err, len(f.opened))
	}
}

func TestActivityFollowStopsCleanlyOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	opened := make(chan struct{})
	hold := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "retry: 10\nevent: ready\ndata: {}\n\n")
		w.(http.Flusher).Flush()
		close(opened)
		<-r.Context().Done()
	}
	f := newActivityFake(t, "", hold)
	done := make(chan error, 1)
	go func() { done <- newFollower(t, f, io.Discard).run(ctx) }()
	<-opened
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("run: %v", err)
	}
}

func TestStreamRefusesAnUnauthorizedKey(t *testing.T) {
	f := newActivityFake(t, "")
	base, err := url.Parse(f.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	c, err := (&app{version: "test"}).clientFor(base, "wrong")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.stream(t.Context(), "activity/stream", nil, ""); !errors.Is(err, errUnauthorized) {
		t.Fatalf("stream: %v", err)
	}
}

func TestActivityDescribesObservationEvents(t *testing.T) {
	cases := []struct {
		eventType string
		data      string
		want      string
	}{
		{"observation.created", `{"title":"Slow checkout"}`, `started the observation "Slow checkout"`},
		{"observation.moved", `{"title":"Slow checkout"}`, `moved the observation "Slow checkout"`},
		{"observation.published", `{"title":"Slow checkout","revision":2}`, `published revision 2 of the observation "Slow checkout"`},
		{"observation.block_added", `{"title":"Slow checkout","block_kind":"panel","state":"requested"}`, `requested a panel block on the observation "Slow checkout"`},
		{"observation.block_removed", `{"title":"Slow checkout","block_kind":"text"}`, `removed a text block from the observation "Slow checkout"`},
		{"thread.opened", `{"object":{"kind":"observation"}}`, "commented on an observation"},
	}
	for _, tc := range cases {
		var e activityEvent
		if err := json.Unmarshal([]byte(`{"type":"`+tc.eventType+`","data":`+tc.data+`}`), &e); err != nil {
			t.Fatal(err)
		}
		if got := describe(e); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.eventType, got, tc.want)
		}
	}
}
