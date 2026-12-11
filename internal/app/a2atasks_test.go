package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	a2aserve "github.com/slashobserve/slashobserve/internal/a2a/serve"
	"github.com/slashobserve/slashobserve/internal/opaquetoken"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func a2aCall(t *testing.T, b booted, path, key, body string) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, b.base+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("A2A-Version", "1.0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		_ = json.Unmarshal(raw, &out)
	}
	if out == nil {
		out = map[string]any{"raw": string(raw)}
	}
	return resp.StatusCode, out
}

func TestAServiceAccountThatTakesA2ATasksAsksTheBuiltInAgent(t *testing.T) {
	dir := t.TempDir()
	caller, _, err := opaquetoken.New("sok_")
	if err != nil {
		t.Fatal(err)
	}
	plain, _, err := opaquetoken.New("sok_")
	if err != nil {
		t.Fatal(err)
	}
	accounts := writeFile(t, dir, "accounts.yaml", "serviceAccounts:\n"+
		"  - name: a2a-caller\n    role: editor\n    takesA2ATasks: true\n    keyFile: "+writeFile(t, dir, "caller.key", caller, 0o600)+"\n"+
		"  - name: plain\n    role: admin\n    keyFile: "+writeFile(t, dir, "plain.key", plain, 0o600)+"\n", 0o600)
	b, _, stop := bootAdmin(t, map[string]string{"SLASHOBSERVE_SERVICE_ACCOUNTS_FILE": accounts, "SLASHOBSERVE_LLM_PROVIDER": "anthropic", "SLASHOBSERVE_LLM_API_KEY": "sk-test", "PATH": fakeHarnessDir(t, filepath.Join(dir, "harness.token")) + ":" + os.Getenv("PATH")})

	status, card := b.do(http.MethodGet, "/.well-known/agent-card.json", "", "")
	if status != http.StatusOK || card["name"] == nil {
		t.Fatalf("card = %d %v", status, card)
	}
	if caps, _ := card["capabilities"].(map[string]any); caps["pushNotifications"] == true {
		t.Errorf("the card offers push notifications: %v", caps)
	}

	send := `{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"messageId":"m1","role":"ROLE_USER","parts":[{"text":"Why is checkout slow?"}]},"configuration":{"returnImmediately":true}}}`
	if status, body := a2aCall(t, b, "/a2a", plain, send); status != http.StatusForbidden || body["code"] != "a2a_not_allowed" {
		t.Errorf("a key without the switch = %d %v", status, body)
	}
	if status, body := a2aCall(t, b, "/a2a", "sok_nope", send); status != http.StatusUnauthorized {
		t.Errorf("an unknown key = %d %v", status, body)
	}
	status, sent := a2aCall(t, b, "/a2a", caller, send)
	result, _ := sent["result"].(map[string]any)
	task, _ := result["task"].(map[string]any)
	id, _ := task["id"].(string)
	if status != http.StatusOK || id == "" || task["contextId"] != id {
		t.Fatalf("send = %d %v", status, sent)
	}
	if status, got := a2aCall(t, b, "/a2a", caller, `{"jsonrpc":"2.0","id":2,"method":"GetTask","params":{"id":"`+id+`"}}`); status != http.StatusOK || !strings.Contains(fmtJSON(got), id) {
		t.Errorf("get = %d %v", status, got)
	}
	if status, got := a2aCall(t, b, "/a2a/v1/tasks/"+id+":cancel", caller, `{}`); status != http.StatusOK {
		t.Errorf("cancel over REST = %d %v", status, got)
	}

	build := `{"jsonrpc":"2.0","id":3,"method":"SendMessage","params":{"message":{"messageId":"m2","role":"ROLE_USER","parts":[{"text":"A checkout dashboard"},{"data":{"skill":"build-dashboard"},"metadata":{"schema":"task.v1"}}]},"configuration":{"returnImmediately":true}}}`
	status, built := a2aCall(t, b, "/a2a", caller, build)
	result, _ = built["result"].(map[string]any)
	task, _ = result["task"].(map[string]any)
	buildID, _ := task["id"].(string)
	if status != http.StatusOK || buildID == "" {
		t.Fatalf("build = %d %v", status, built)
	}
	if status, run := b.do(http.MethodGet, "/api/v1/observe/"+buildID, caller, ""); status != http.StatusOK || run["request"].(map[string]any)["kind"] != "build" {
		t.Errorf("the build run = %d %v", status, run)
	}

	if status, body := b.do(http.MethodPatch, "/api/v1/workspace/settings", plain, `{"settings":{"builtin_agent":"off"}}`); status != http.StatusOK {
		t.Fatalf("turn off = %d %v", status, body)
	}
	if status, body := b.do(http.MethodGet, "/.well-known/agent-card.json", "", ""); status != http.StatusNotFound || body["code"] != "agent_off" {
		t.Errorf("card with the agent off = %d %v", status, body)
	}
	if status, body := a2aCall(t, b, "/a2a", caller, send); status != http.StatusNotFound || body["code"] != "agent_off" {
		t.Errorf("send with the agent off = %d %v", status, body)
	}
	stop()
}

func TestAStartTheServerCannotTakeNowIsUnavailable(t *testing.T) {
	for _, err := range []error{revisions.ErrUnavailable, revisions.ErrTooManyRequests} {
		var refusal *a2aserve.Refusal
		if got := startRefusal(err); !errors.As(got, &refusal) || refusal.Kind != a2aserve.KindUnavailable || refusal.Public != err.Error() {
			t.Errorf("%v -> %#v", err, got)
		}
	}
	var refusal *a2aserve.Refusal
	if got := startRefusal(revisions.ErrForbidden); !errors.As(got, &refusal) || refusal.Kind != a2aserve.KindForbidden {
		t.Errorf("forbidden -> %#v", got)
	}
}

func fmtJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}
