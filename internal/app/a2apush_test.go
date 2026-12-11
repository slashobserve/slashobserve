package app

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/slashobserve/slashobserve/internal/a2a/inbound"
	"github.com/slashobserve/slashobserve/internal/egress/domains"
	"github.com/slashobserve/slashobserve/internal/egress/egresstest"
)

type pushHosts domains.List

func (p pushHosts) Allowed(context.Context) (domains.List, error) { return domains.List(p), nil }

func TestThePushPosterSaysWhichFailuresCanNeverBeDelivered(t *testing.T) {
	t.Parallel()
	pattern, err := domains.ParsePattern("hooks.example")
	if err != nil {
		t.Fatal(err)
	}
	poster := a2aPoster{client: egresstest.NewClient(t, pushHosts{pattern}, http.NotFoundHandler(), "hooks.example", "other.example")}
	header := http.Header{inbound.NotificationTokenHeader: {"tok"}}
	for _, url := range []string{"https://other.example/a", "https://hooks.example/a", "::"} {
		if _, err := poster.Post(t.Context(), url, header, nil); !errors.Is(err, inbound.ErrUndeliverable) {
			t.Errorf("%s: %v", url, err)
		}
	}
}

func TestAPushHostIsTheUrlsHostName(t *testing.T) {
	t.Parallel()
	if pushHost("https://hooks.example:8443/a?b=c") != "hooks.example" || pushHost("::") != "" {
		t.Error("pushHost")
	}
}
