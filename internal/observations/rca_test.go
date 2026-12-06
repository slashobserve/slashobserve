package observations_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/folders/foldertest"
)

type rcaJSON struct {
	ID               string           `json:"id"`
	ObservationID    string           `json:"observation_id"`
	Revision         int              `json:"revision"`
	Title            string           `json:"title"`
	Summary          *string          `json:"summary"`
	ObservationState string           `json:"observation_state"`
	From             *string          `json:"from"`
	Blocks           []map[string]any `json:"blocks"`
	State            string           `json:"state"`
	AllowedActions   []string         `json:"allowed_actions"`
}

func (w *world) publish(t *testing.T, as, observation string) rcaJSON {
	t.Helper()
	rec := w.api.do(t, as, http.MethodPost, "/api/v1/observations/"+observation+"/rcas", "")
	wantStatus(t, rec, http.StatusCreated)
	return decode[struct {
		RCA rcaJSON `json:"rca"`
	}](t, rec).RCA
}

func (w *world) share(t *testing.T, by auth.Principal, rca string) {
	t.Helper()
	w.db.Exec(t, `INSERT INTO public_links (workspace_id, rca_id, token_hash, display_prefix, variables, created_by_kind, created_by_id)
		VALUES ('00000000-0000-0000-0000-000000000001', $1, sha256(gen_random_uuid()::text::bytea), 'so_pub', 'frozen', 'user', $2)`, rca, by.ID)
}

func TestPublishingFreezesTheLivePageIntoNumberedRevisions(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)
	w.user(t, "vi", auth.RoleViewer)
	w.user(t, "co", auth.RoleCommenter)
	admin := w.user(t, "root", auth.RoleAdmin)
	o := w.create(t, ed, w.general, "Incident", textBlock("what happened"), panelBlock(errorsPanel))
	source := w.blocks(t, "ed", o.ID)[1].ID
	w.addBlock(t, "ed", o.ID, `{"kind":"snapshot","from_block_id":"`+source+`","height":240}`)
	w.addBlock(t, "co", o.ID, `{"kind":"text","body":{"markdown":"not yet kept"}}`)
	first := w.publish(t, "ed", o.ID)
	if first.Revision != 1 || first.State != "published" || first.Title != "Incident" || first.Summary != nil || first.ObservationState != "open" {
		t.Errorf("first = %+v", first)
	}
	if strings.Join(first.AllowedActions, ",") != "withdraw" {
		t.Errorf("an editor may = %v", first.AllowedActions)
	}
	if len(first.Blocks) != 3 || first.Blocks[0]["kind"] != "text" || first.Blocks[0]["markdown"] != "what happened" || first.Blocks[1]["kind"] != "snapshot" || first.Blocks[1]["title"] != "Errors" || first.Blocks[2]["height"] != float64(240) {
		t.Errorf("blocks = %+v", first.Blocks)
	}
	if n := w.count(t, `SELECT count(*) FROM activity WHERE target_id = $1 AND type = 'observation.published'`, o.ID); n != 1 {
		t.Errorf("published events = %d", n)
	}
	w.logs.Find(t, "observation published")
	frames, err := w.svc.RCASnapshotFrames(t.Context(), id(t, o.ID), 1, id(t, first.Blocks[1]["snapshot_id"].(string)))
	if err != nil || !strings.Contains(string(frames), `"frames"`) {
		t.Errorf("frames = %s %v", frames, err)
	}
	if _, err := w.svc.RCASnapshotFrames(t.Context(), id(t, o.ID), 1, id(t, unknownID)); err == nil {
		t.Error("a snapshot outside the revision was served")
	}
	if _, err := w.svc.RCASnapshotFrames(t.Context(), id(t, o.ID), 9, id(t, unknownID)); err == nil {
		t.Error("an unknown revision was served")
	}
	if _, err := w.svc.Resolve(ctxAs(t, ed), ed, id(t, o.ID), "root cause found"); err != nil {
		t.Fatal(err)
	}
	second := w.publish(t, "ed", o.ID)
	if second.Revision != 2 || *second.Summary != "root cause found" || second.ObservationState != "resolved" {
		t.Errorf("second = %+v", second)
	}
	rec := w.api.do(t, "vi", http.MethodGet, "/api/v1/observations/"+o.ID+"/rcas", "")
	wantStatus(t, rec, http.StatusOK)
	list := decode[struct {
		RCAs []rcaJSON `json:"rcas"`
	}](t, rec).RCAs
	if len(list) != 2 || list[0].Revision != 2 || list[0].State != "published" || list[1].State != "superseded" || len(list[1].AllowedActions) != 0 {
		t.Errorf("list = %s", rec.Body)
	}
	rec = w.api.do(t, "root", http.MethodGet, "/api/v1/observations/"+o.ID+"/rcas/1", "")
	wantStatus(t, rec, http.StatusOK)
	if got := decode[struct {
		RCA rcaJSON `json:"rca"`
	}](t, rec).RCA; got.State != "superseded" || strings.Join(got.AllowedActions, ",") != "share,withdraw" {
		t.Errorf("an admin reads = %s", rec.Body)
	}
	w.share(t, admin, first.ID)
	rec = w.api.do(t, "ed", http.MethodDelete, "/api/v1/observations/"+o.ID+"/rcas/1", "")
	wantError(t, rec, 409, "rca_shared", "this revision still has public links; revoke them before withdrawing it")
	if refusal := decode[map[string]any](t, rec); refusal["state"] != "shared" || fmt.Sprint(refusal["allowed_actions"]) != "[]" {
		t.Errorf("refusal = %s", rec.Body)
	}
	wantError(t, w.api.do(t, "vi", http.MethodDelete, "/api/v1/observations/"+o.ID+"/rcas/2", ""), 403, "forbidden_role", "")
	wantStatus(t, w.api.do(t, "ed", http.MethodDelete, "/api/v1/observations/"+o.ID+"/rcas/2", ""), http.StatusNoContent)
	w.logs.Find(t, "observation revision withdrawn")
	wantError(t, w.api.do(t, "ed", http.MethodDelete, "/api/v1/observations/"+o.ID+"/rcas/2", ""), 404, "not_found", "RCA revision not found")
	wantError(t, w.api.do(t, "ed", http.MethodGet, "/api/v1/observations/"+o.ID+"/rcas/2", ""), 404, "not_found", "RCA revision not found")
	wantError(t, w.api.do(t, "ed", http.MethodGet, "/api/v1/observations/"+o.ID+"/rcas/0", ""), 400, "invalid_request", "revision must be a positive integer")
	wantError(t, w.api.do(t, "ed", http.MethodDelete, "/api/v1/observations/"+o.ID+"/rcas/x", ""), 400, "invalid_request", "revision must be a positive integer")
	wantError(t, w.api.do(t, "ed", http.MethodGet, "/api/v1/observations/"+o.ID+"/rcas/99999999999", ""), 404, "not_found", "RCA revision not found")
	wantError(t, w.api.do(t, "ed", http.MethodDelete, "/api/v1/observations/"+o.ID+"/rcas/99999999999", ""), 404, "not_found", "RCA revision not found")
	for _, path := range []string{"/api/v1/observations/x/rcas", "/api/v1/observations/x/rcas/1"} {
		wantError(t, w.api.do(t, "ed", http.MethodGet, path, ""), 400, "invalid_request", "")
	}
	wantError(t, w.api.do(t, "ed", http.MethodPost, "/api/v1/observations/x/rcas", ""), 400, "invalid_request", "")
	wantError(t, w.api.do(t, "ed", http.MethodDelete, "/api/v1/observations/x/rcas/1", ""), 400, "invalid_request", "")
	wantError(t, w.api.do(t, "vi", http.MethodPost, "/api/v1/observations/"+o.ID+"/rcas", ""), 403, "forbidden_role", "")
}

func TestPublishingAnUnchangedTextPageIsRefused(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)
	o := w.create(t, ed, w.general, "Words", textBlock("only text"))
	w.publish(t, "ed", o.ID)
	rec := w.api.do(t, "ed", http.MethodPost, "/api/v1/observations/"+o.ID+"/rcas", "")
	wantError(t, rec, 409, "rca_unchanged", "revision 1 already holds this page; change the observation before publishing again")
	if refusal := decode[map[string]any](t, rec); refusal["state"] != "open" || fmt.Sprint(refusal["allowed_actions"]) != "[update move resolve publish delete]" {
		t.Errorf("refusal = %s", rec.Body)
	}
	if _, err := w.svc.AddBlock(ctxAs(t, ed), ed, id(t, o.ID), textBlock("more")); err != nil {
		t.Fatal(err)
	}
	if again := w.publish(t, "ed", o.ID); again.Revision != 2 {
		t.Errorf("again = %+v", again)
	}
	w.db.Exec(t, `INSERT INTO observation_rcas (workspace_id, observation_id, revision, title, observation_state, content, created_by_kind, created_by_id, created_by_name)
		SELECT '00000000-0000-0000-0000-000000000001', $1, g, 'Words', 'open', '{"blocks":[]}', 'user', $2, 'ed' FROM generate_series(3, 50) g`, o.ID, ed.ID)
	wantError(t, w.api.do(t, "ed", http.MethodPost, "/api/v1/observations/"+o.ID+"/rcas", ""), 409, "rca_limit", "an observation keeps at most 50 RCA revisions")
	rec = w.api.do(t, "ed", http.MethodGet, "/api/v1/observations/"+o.ID+"/rcas/3", "")
	wantStatus(t, rec, http.StatusOK)
	if blocks := decode[map[string]map[string]any](t, rec)["rca"]["blocks"]; fmt.Sprint(blocks) != "[]" {
		t.Errorf("empty content = %v", blocks)
	}
}

func TestAPanelThatCannotBeFrozenNamesItsBlock(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)
	o := w.create(t, ed, w.general, "Failing", textBlock("intro"), panelBlock(errorsPanel))
	w.freezer.fail(fmt.Errorf("prometheus: %w", datasource.ErrUnavailable))
	rec := w.api.do(t, "ed", http.MethodPost, "/api/v1/observations/"+o.ID+"/rcas", "")
	wantError(t, rec, 422, "panel_failed", "a panel could not be frozen: block 1")
	issues := decode[map[string]any](t, rec)["issues"].([]any)
	if issue := issues[0].(map[string]any); issue["path"] != "/blocks/1" || issue["code"] != "datasource_unavailable" {
		t.Errorf("issue = %v", issue)
	}
	w.freezer.fail(errors.New("secret upstream detail"))
	rec = w.api.do(t, "ed", http.MethodPost, "/api/v1/observations/"+o.ID+"/rcas", "")
	wantError(t, rec, 422, "panel_failed", "")
	if issue := decode[map[string]any](t, rec)["issues"].([]any)[0].(map[string]any); issue["code"] != "query_failed" || issue["message"] != "a panel could not be frozen" {
		t.Errorf("issue = %v", issue)
	}
	w.logs.AssertSafeFailure(t, w.logs.Find(t, "freeze a panel for publishing"), "internal", "secret upstream detail")
	w.freezer.fail(nil)
	w.freezer.data = []byte(`{"x":"` + strings.Repeat("x", 2<<20) + `"}`)
	wantError(t, w.api.do(t, "ed", http.MethodPost, "/api/v1/observations/"+o.ID+"/rcas", ""), 422, "snapshot_too_large", "")
	if n := w.count(t, `SELECT count(*) FROM observation_rcas`); n != 0 {
		t.Errorf("%d revisions were written", n)
	}
}

func TestAnAdminsOnlyFolderOffersNoShare(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	admin := w.user(t, "root", auth.RoleAdmin)
	folder := foldertest.AdminsOnly(t, w.db, "Admins")
	o := w.create(t, admin, folder, "Quiet", textBlock("t"))
	if got := w.publish(t, "root", o.ID); strings.Join(got.AllowedActions, ",") != "withdraw" {
		t.Errorf("allowed = %v", got.AllowedActions)
	}
	rec := w.api.do(t, "root", http.MethodGet, "/api/v1/observations/"+o.ID+"/rcas", "")
	if got := decode[map[string][]rcaJSON](t, rec)["rcas"][0]; strings.Join(got.AllowedActions, ",") != "withdraw" {
		t.Errorf("listed = %v", got.AllowedActions)
	}
}
