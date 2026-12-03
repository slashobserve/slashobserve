package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestModelGoesWithTheRunOnlyWhenNamed(t *testing.T) {
	queued := `{"request":{"id":"` + rerunNewID + `","status":"queued","state":"queued","steps":[]}}`
	cases := []struct {
		name string
		args []string
		want any
	}{
		{"a prompt", []string{"latency of checkout", "--no-wait", "--model", " other-m "}, "other-m"},
		{"an investigation", []string{"investigate", "why is checkout slow", "--no-wait", "--model", "other-m"}, "other-m"},
		{"no model", []string{"latency of checkout", "--no-wait"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call, _, stderr, code := runAgainst(t, http.StatusAccepted, queued, tc.args...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			var body map[string]any
			if err := json.Unmarshal([]byte(call.body), &body); err != nil {
				t.Fatalf("body %q: %v", call.body, err)
			}
			if body["model"] != tc.want {
				t.Fatalf("model = %v, want %v in %s", body["model"], tc.want, call.body)
			}
		})
	}
	call, _, stderr, code := runAgainst(t, http.StatusAccepted, queued, "latency of checkout", "--model", " ")
	if code != 2 || call.method != "" || !strings.Contains(stderr, "--model must not be empty") {
		t.Fatalf("an empty --model: exit %d, stderr %q, call %+v", code, stderr, call)
	}
}

func TestARefusedModelSaysWhichOnesTheServerAllows(t *testing.T) {
	reply := `{"error":"model is not one the agent may run on; pick one of default-m, other-m","code":"model_not_allowed"}`
	_, _, stderr, code := runAgainst(t, http.StatusBadRequest, reply, "latency of checkout", "--model", "third-m")
	if code != 1 || !strings.Contains(stderr, "default-m, other-m") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestDoctorNamesTheOtherModels(t *testing.T) {
	cases := map[string]string{
		`{"available":true,"provider":"openai","model":"default-m","models":["default-m","other-m","third-m"],"effort":null}`: "openai default-m; --model also takes other-m, third-m",
		`{"available":true,"provider":"openai","model":"default-m","models":["default-m"],"effort":null}`:                     "openai default-m",
	}
	for reply, want := range cases {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(reply))
		}))
		base, err := url.Parse(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		c := &client{base: base, http: server.Client()}
		status, detail := checkModel(t.Context(), c)
		server.Close()
		if status != checkOK || detail != want {
			t.Fatalf("checkModel = %q, %q, want %q", status, detail, want)
		}
	}
}
