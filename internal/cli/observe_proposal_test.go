package cli

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestARevisionThatEndsInAProposalReportsItInsteadOfAVersion(t *testing.T) {
	const id = "bbbbbbbb-2222-3333-4444-555555555555"
	cases := []struct {
		name    string
		waiting string
		want    []string
	}{
		{
			name:    "waiting for the requester",
			waiting: `{"kind":"requester","person":{"kind":"user","id":"u1","name":"Ana"}}`,
			want: []string{
				"Proposal ready; nothing changes until it is merged as version 8",
				"Panels: 2 added, 1 changed, 1 removed, 0 moved",
				"Merge it with: observe proposals merge " + testProposal + " --revision 1",
				"Or discard it with: observe proposals discard " + testProposal,
			},
		},
		{
			name:    "waiting for an editor",
			waiting: `{"kind":"editors","person":{"kind":"user","id":"u2","name":"Priya"}}`,
			want:    []string{"Proposal ready", "Waiting for Priya, who can edit the dashboard"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v1/observe/" + id:
					_, _ = fmt.Fprintf(w, `{"request":{"id":"%s","kind":"build","status":"succeeded","dashboard_id":"%s","result_kind":"proposal","result_version":null,"proposal_id":"%s","url":null,"steps":[]}}`, id, testDashboard, testProposal)
				case "/api/v1/proposals/" + testProposal:
					body := strings.TrimSuffix(proposalJSON("open", 1, "", false), "}") +
						`,"spec":{},"changes":[],"conflicts":[],"target_version":8,"panel_counts":{"added":2,"changed":1,"removed":1,"moved":0},"panel_changes":[],"waiting_for":` + tc.waiting + `}`
					_, _ = fmt.Fprint(w, body)
				default:
					w.WriteHeader(http.StatusNotFound)
					_, _ = fmt.Fprint(w, `{"error":"not found","code":"not_found"}`)
				}
			}))
			t.Cleanup(server.Close)
			var stdout, stderr bytes.Buffer
			code := Main([]string{"--server", server.URL, "--token", "k", "status", id, "--wait"}, IO{In: strings.NewReader(""), Out: &stdout, Err: &stderr}, "test")
			if want := server.URL + "/proposals/" + testProposal; code != 0 || strings.TrimSpace(stdout.String()) != want {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
			}
			for _, w := range tc.want {
				if !strings.Contains(stderr.String(), w) {
					t.Errorf("stderr %q lacks %q", stderr.String(), w)
				}
			}
			if strings.Contains(stderr.String(), "Saved version") {
				t.Errorf("stderr %q reports a version", stderr.String())
			}
		})
	}
}
