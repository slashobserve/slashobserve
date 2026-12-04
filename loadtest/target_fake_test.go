package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

type fakeTarget struct {
	srv         *httptest.Server
	created     string
	annotating  func()
	mu          sync.Mutex
	subscribers []chan string
	annotations int
	mcpCalls    map[string]int
	polls       map[string]int
}

func newFakeTarget(t *testing.T, created string) *fakeTarget {
	t.Helper()
	f := &fakeTarget{created: created, mcpCalls: map[string]int{}, polls: map[string]int{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func createdDashboard(id string, panels int) string {
	list := make([]string, panels)
	for i := range list {
		list[i] = fmt.Sprintf(`{"id":"p%d"}`, i)
	}
	return `{"dashboard":{"id":` + jsonString(id) + `},"version":{"version":1,"spec":{"panels":[` + strings.Join(list, ",") + `]}}}`
}

func jsonString(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

func (f *fakeTarget) count(counts map[string]int, key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	counts[key]++
	return counts[key]
}

func (f *fakeTarget) serve(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	path := r.URL.Path
	switch {
	case path == "/metrics":
		_, _ = io.WriteString(w, "process_resident_memory_bytes 1000\nslashobserve_datasource_slots_in_use{datasource=\"prom\"} 2\n")
	case r.Method == http.MethodPost && path == "/api/v1/dashboards":
		if f.created == "" {
			http.Error(w, `{"code":"internal"}`, http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, f.created)
	case strings.HasSuffix(path, "/data"):
		<-r.Context().Done()
	case strings.HasPrefix(path, "/api/v1/dashboards/"):
		_, _ = io.WriteString(w, `{}`)
	case path == "/mcp":
		f.mcp(w, r)
	case path == "/api/v1/activity/stream":
		f.stream(w, r, key)
	case path == "/api/v1/annotations":
		f.annotate(w)
	case r.Method == http.MethodPost && path == "/api/v1/observe":
		f.submit(w, key)
	case strings.HasPrefix(path, "/api/v1/observe/"):
		f.poll(w, strings.TrimPrefix(path, "/api/v1/observe/"))
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeTarget) mcp(w http.ResponseWriter, r *http.Request) {
	var call struct {
		Params struct {
			Name string `json:"name"`
		} `json:"params"`
	}
	_ = json.NewDecoder(r.Body).Decode(&call)
	switch call.Params.Name {
	case "list_datasources":
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"code":"busy","message":"too many calls"}`)
	case "list_metrics":
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"code":"internal"}`)
	case "query_instant":
		_, _ = io.WriteString(w, "event: message\ndata: {\"result\":{\"isError\":true,\"content\":[{\"text\":\"bad query\"}]}}\n\n")
	default:
		if f.count(f.mcpCalls, call.Params.Name) > 1 {
			<-r.Context().Done()
			return
		}
		_, _ = io.WriteString(w, `{"result":{"content":[{"text":"ok"}]}}`)
	}
}

func (f *fakeTarget) stream(w http.ResponseWriter, r *http.Request, key string) {
	switch key {
	case "sok_v1":
		w.WriteHeader(http.StatusForbidden)
		return
	case "sok_v2":
		conn, _, err := http.NewResponseController(w).Hijack()
		if err == nil {
			_ = conn.Close()
		}
		return
	case "sok_v3":
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, ": no ready event\n")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	if key == "sok_v4" {
		_, _ = io.WriteString(w, "event: ready\ndata: {}\n\n")
		return
	}
	events := make(chan string, 8)
	f.mu.Lock()
	f.subscribers = append(f.subscribers, events)
	f.mu.Unlock()
	_, _ = io.WriteString(w, "event: ready\ndata: {}\n\n")
	_ = http.NewResponseController(w).Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-events:
			_, _ = io.WriteString(w, ev)
			_ = http.NewResponseController(w).Flush()
		}
	}
}

func (f *fakeTarget) annotate(w http.ResponseWriter) {
	if f.annotating != nil {
		f.annotating()
	}
	f.mu.Lock()
	f.annotations++
	n, subscribers := f.annotations, f.subscribers
	f.mu.Unlock()
	switch n {
	case 1:
		for _, s := range subscribers {
			s <- "event: activity\ndata: {\"type\":\"annotation.created\",\"target\":{\"id\":\"a1\"}}\n\n"
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"a1"}`)
	case 2:
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"code":"internal"}`)
	default:
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{}`)
	}
}

func (f *fakeTarget) submit(w http.ResponseWriter, key string) {
	switch key {
	case "sok_e1":
		w.WriteHeader(submitAccepts)
		_, _ = io.WriteString(w, `{"request":{}}`)
	case "sok_e2":
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"code":"internal"}`)
	case "sok_e3":
		w.WriteHeader(tooManyRequests)
		_, _ = io.WriteString(w, `{"code":"rate_limited"}`)
	default:
		w.WriteHeader(submitAccepts)
		_, _ = io.WriteString(w, map[string]string{"sok_e0": `{"request":{"id":"r0"}}`, "sok_e4": `{"request":{"id":"r4"}}`, "sok_e5": `{"request":{"id":"r5"}}`}[key])
	}
}

func (f *fakeTarget) poll(w http.ResponseWriter, id string) {
	n := f.count(f.polls, id)
	switch {
	case id == "r0" && n == 1:
		w.WriteHeader(http.StatusInternalServerError)
	case id == "r0":
		_, _ = io.WriteString(w, `{"request":{"status":"succeeded","attempts":2}}`)
	case id == "r4" && n == 1:
		_, _ = io.WriteString(w, `{"request":`)
	case id == "r4":
		_, _ = io.WriteString(w, `{"request":{"status":"failed","attempts":1,"failure_code":"model_error","error":"key sok_secret refused"}}`)
	default:
		_, _ = io.WriteString(w, `{"request":{"status":"running"}}`)
	}
}

func fakeConfig(t *testing.T, f *fakeTarget, args ...string) *config {
	t.Helper()
	dir := t.TempDir()
	viewers := keyFile(t, dir, "viewers", "sok_v0\nsok_v1\nsok_v2\nsok_v3\nsok_v4\n")
	editors := keyFile(t, dir, "editors", "sok_e0\nsok_e1\nsok_e2\nsok_e3\nsok_e4\nsok_e5\n")
	base := []string{"--target", f.srv.URL, "--label", "fake", "--out", dir, "--viewer-keys", viewers, "--editor-keys", editors, "--ramp", "0s"}
	cfg, err := parseFlags(append(base, args...), &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func readReport(t *testing.T, stdout string) report {
	t.Helper()
	_, after, _ := strings.Cut(stdout, "report directory: ")
	dir, _, _ := strings.Cut(after, "\n")
	raw, err := fs.ReadFile(os.DirFS(dir), "report.json")
	if err != nil {
		t.Fatal(err)
	}
	var r report
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func metricsOf(r report) map[string]string {
	out := map[string]string{}
	for _, s := range r.Sections {
		for _, m := range s.Metrics {
			out[s.Title+": "+m.Name] = m.text()
		}
	}
	return out
}

func gatesOf(r report) map[string]bool {
	out := map[string]bool{}
	for _, g := range r.Gates {
		out[g.Name] = g.Pass
	}
	return out
}

func canceled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}
