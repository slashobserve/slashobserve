package datasourceadmin

import (
	"errors"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func TestAReasonIsOneShortLine(t *testing.T) {
	for _, tc := range []struct {
		raw string
		ok  bool
	}{
		{"", true},
		{" need it for the payments incident ", true},
		{"two\nlines", false},
		{"carriage\rreturn", false},
		{strings.Repeat("x", MaxAccessReasonRunes), true},
		{strings.Repeat("x", MaxAccessReasonRunes+1), false},
	} {
		if _, err := cleanReason(tc.raw); (err == nil) != tc.ok {
			t.Errorf("cleanReason(%q) = %v, want ok %v", tc.raw, err, tc.ok)
		}
	}
}

func TestOnlyAPersonWhoCannotReadADatasourceMayAskForIt(t *testing.T) {
	for _, tc := range []struct {
		role     auth.Role
		audience datasource.Audience
		ok       bool
	}{
		{auth.RoleViewer, datasource.AudienceAdmins, true},
		{auth.RoleEditor, datasource.AudienceAdmins, true},
		{auth.RoleAdmin, datasource.AudienceAdmins, false},
		{auth.RoleViewer, datasource.AudienceEveryone, false},
	} {
		err := mayAskForAccess(auth.Principal{Role: tc.role}, tc.audience)
		if (err == nil) != tc.ok {
			t.Errorf("%s asking for an %s datasource = %v, want ok %v", tc.role, tc.audience, err, tc.ok)
		}
	}
}

func member(t *testing.T, r *rig, subject string, role auth.Role) auth.Principal {
	t.Helper()
	u, err := r.db.Queries().UpsertUser(reading(t.Context()), dbsqlc.UpsertUserParams{OidcIssuer: "issuer", OidcSubject: subject, Email: subject + "@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	return auth.Principal{Kind: auth.KindUser, ID: u.ID.String(), Name: subject, Email: subject + "@example.com", Role: role}
}

func adminsOnly(t *testing.T, r *rig, svc *Service, uid string) {
	t.Helper()
	r.database.Exec(t, `UPDATE users SET role = 'admin' WHERE id = $1`, r.admin.ID)
	def := prometheus(uid, "https://prom.example.com")
	def.Audience = datasource.AudienceAdmins
	if _, err := svc.Create(reading(t.Context()), r.admin, def, Secrets{}); err != nil {
		t.Fatal(err)
	}
}

func inboxOf(t *testing.T, r *rig, p auth.Principal) []activity.InboxItem {
	t.Helper()
	page, err := activity.NewStore(r.db, r.access).Inbox(reading(t.Context()), p, activity.ViewForYou, activity.TriageOpen, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	return page.Items
}

func TestAMemberAsksAdminsForReadAccessOncePerDatasource(t *testing.T) {
	r, svc := newRig(t, testKey)
	ctx := reading(t.Context())
	adminsOnly(t, r, svc, "audit")
	if _, err := svc.Create(ctx, r.admin, prometheus("metrics", "https://prom.example.com"), Secrets{}); err != nil {
		t.Fatal(err)
	}
	ada := member(t, r, "bo", auth.RoleViewer)

	asked, err := svc.RequestAccess(ctx, ada, "audit", " for the payments incident ")
	if err != nil {
		t.Fatal(err)
	}
	if asked.State != AccessOpen || asked.Reason != "for the payments incident" || asked.DatasourceUID != "audit" {
		t.Fatalf("request = %+v", asked)
	}
	var open *AccessOpenError
	if _, err := svc.RequestAccess(ctx, ada, "audit", ""); !errors.As(err, &open) || !open.RequestedAt.Equal(asked.CreatedAt) {
		t.Fatalf("a second request = %v, want the open one at %v", err, asked.CreatedAt)
	}
	for name, tc := range map[string]struct {
		by   auth.Principal
		uid  string
		want error
	}{
		"an Admin":                  {r.admin, "audit", ErrAlreadyReadable},
		"a datasource for everyone": {ada, "metrics", ErrAlreadyReadable},
		"an unknown datasource":     {ada, "missing", ErrNotFound},
		"a key":                     {auth.Principal{Kind: auth.KindServiceAccount, ID: ada.ID, Role: auth.RoleViewer}, "audit", ErrNotAPerson},
	} {
		if _, err := svc.RequestAccess(ctx, tc.by, tc.uid, ""); !errors.Is(err, tc.want) {
			t.Errorf("%s: RequestAccess = %v, want %v", name, err, tc.want)
		}
	}
	if _, err := svc.RequestAccess(ctx, ada, "audit", "two\nlines"); !errors.Is(err, ErrInvalidReason) {
		t.Fatalf("a two-line reason = %v", err)
	}

	items := inboxOf(t, r, r.admin)
	if len(items) != 1 || items[0].Reason != activity.ReasonDatasourceAccess || items[0].TargetTitle != "Metrics audit" || items[0].Excerpt != "for the payments incident" {
		t.Fatalf("the Admin's inbox = %+v, want the request with the datasource name and the reason", items)
	}
	if got := inboxOf(t, r, ada); len(got) != 0 {
		t.Fatalf("the requester's inbox = %+v, want nothing", got)
	}
	listed, err := svc.AccessRequests(ctx, r.admin, "audit")
	if err != nil || len(listed) != 1 || listed[0].ID != asked.ID {
		t.Fatalf("AccessRequests = %+v, %v", listed, err)
	}
	if audited := r.database.AuditEvents(t, "datasource_access.request"); len(audited) != 1 {
		t.Fatalf("audit entries = %+v, want one", audited)
	}
}

func TestGrantingOpensTheDatasourceToEveryoneAndSettlesEveryOpenRequest(t *testing.T) {
	r, svc := newRig(t, testKey)
	ctx := reading(t.Context())
	adminsOnly(t, r, svc, "audit")
	bo, cy := member(t, r, "bo", auth.RoleViewer), member(t, r, "cy", auth.RoleEditor)
	first, err := svc.RequestAccess(ctx, bo, "audit", "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.RequestAccess(ctx, cy, "audit", "")
	if err != nil {
		t.Fatal(err)
	}
	id, _ := db.ParseUUID(first.ID)
	granted, err := svc.GrantAccess(ctx, r.admin, id)
	if err != nil {
		t.Fatal(err)
	}
	if granted.State != AccessGranted {
		t.Fatalf("granted = %+v", granted)
	}
	if err := readsAs(t, r, bo, "audit"); err != nil {
		t.Fatalf("the requester cannot read the datasource after the grant: %v", err)
	}
	other, _ := db.ParseUUID(second.ID)
	var decided *AccessDecidedError
	if _, err := svc.DeclineAccess(ctx, r.admin, other); !errors.As(err, &decided) || decided.State != AccessGranted {
		t.Fatalf("declining the other request = %v, want it already granted", err)
	}
	if _, err := svc.GrantAccess(ctx, r.admin, id); !errors.As(err, &decided) {
		t.Fatalf("a second grant = %v, want already decided", err)
	}
	if items := inboxOf(t, r, r.admin); len(items) != 0 {
		t.Fatalf("the Admin's inbox after the grant = %+v", items)
	}
	if granted := r.database.AuditEvents(t, "datasource_access.grant"); len(granted) != 2 {
		t.Fatalf("granted entries = %+v, want one per request", granted)
	}
	if _, err := svc.RequestAccess(ctx, bo, "audit", ""); !errors.Is(err, ErrAlreadyReadable) {
		t.Fatalf("asking again after the grant = %v", err)
	}
}

func TestADeclinedRequestLeavesTheDatasourceForAdminsAndMayBeAskedAgain(t *testing.T) {
	r, svc := newRig(t, testKey)
	ctx := reading(t.Context())
	adminsOnly(t, r, svc, "audit")
	bo := member(t, r, "bo", auth.RoleViewer)
	asked, err := svc.RequestAccess(ctx, bo, "audit", "")
	if err != nil {
		t.Fatal(err)
	}
	id, _ := db.ParseUUID(asked.ID)
	declined, err := svc.DeclineAccess(ctx, r.admin, id)
	if err != nil || declined.State != AccessDeclined {
		t.Fatalf("DeclineAccess = %+v, %v", declined, err)
	}
	if err := readsAs(t, r, bo, "audit"); err == nil {
		t.Fatal("a declined requester reads the datasource")
	}
	if _, err := svc.RequestAccess(ctx, bo, "audit", "again"); err != nil {
		t.Fatalf("asking again after a decline = %v", err)
	}
}

func TestOpeningADatasourceInItsSettingsGrantsItsOpenRequests(t *testing.T) {
	r, svc := newRig(t, testKey)
	ctx := reading(t.Context())
	adminsOnly(t, r, svc, "audit")
	bo := member(t, r, "bo", auth.RoleViewer)
	asked, err := svc.RequestAccess(ctx, bo, "audit", "")
	if err != nil {
		t.Fatal(err)
	}
	current, err := svc.Get(ctx, "audit")
	if err != nil {
		t.Fatal(err)
	}
	def := current.Definition
	def.Audience = datasource.AudienceEveryone
	if _, err := svc.Update(ctx, r.admin, "audit", def, SecretsChange{}); err != nil {
		t.Fatal(err)
	}
	id, _ := db.ParseUUID(asked.ID)
	row, err := svc.accessRequest(ctx, id)
	if err != nil || requestOf(row).State != AccessGranted {
		t.Fatalf("the request after opening = %+v, %v", row, err)
	}
}
