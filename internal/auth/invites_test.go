package auth

import (
	"context"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestAnInviteInMultiModeSignsInToTheInvitingWorkspace(t *testing.T) {
	t.Parallel()
	payments := workspace.Workspace{ID: uuid.New()}
	served := workspace.NewServed()
	served.Serve(payments, "payments")
	inPayments := workspace.With(context.Background(), payments)
	for _, c := range []struct {
		multi bool
		want  string
	}{
		{false, "https://so.test/login"},
		{true, "https://so.test/api/v1/auth/login?return_to=%2Fw%2Fpayments%2F"},
	} {
		s, err := New(Config{PublicURL: &url.URL{Scheme: "https", Host: "so.test"}, IssuerURL: "https://idp.test", Multi: c.multi, Served: served}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.SignInURL(inPayments); got != c.want {
			t.Errorf("multi %v: sign-in link = %q, want %q", c.multi, got, c.want)
		}
	}
}
