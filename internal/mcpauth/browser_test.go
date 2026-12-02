package mcpauth

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/slashobserve/slashobserve/internal/opaquetoken"
)

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestBrowserCookieTakesTheHostPrefixOnlyUnderHTTPS(t *testing.T) {
	for _, c := range []struct {
		publicURL string
		name      string
		secure    bool
	}{
		{"https://observe.example.com", "__Host-so_connect", true},
		{"http://localhost:8080", "so_connect", false},
	} {
		b := newBrowserBinding(mustURL(t, c.publicURL))
		cookie := b.cookie("sow_x")
		if cookie.Name != c.name || cookie.Secure != c.secure {
			t.Errorf("%s: cookie %q secure %v, want %q secure %v", c.publicURL, cookie.Name, cookie.Secure, c.name, c.secure)
		}
		if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" {
			t.Errorf("%s: cookie attributes %+v", c.publicURL, cookie)
		}
		if cookie.MaxAge != int(requestTTL.Seconds()) {
			t.Errorf("%s: cookie lives %d seconds, want the request's %v", c.publicURL, cookie.MaxAge, requestTTL)
		}
	}
}

func TestBrowserBindingReusesAWellFormedCookieAndIgnoresAnyOther(t *testing.T) {
	b := newBrowserBinding(mustURL(t, "https://observe.example.com"))
	held, _, err := opaquetoken.New(browserPrefix)
	if err != nil {
		t.Fatal(err)
	}
	withCookie := func(name, value string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/oauth/authorize", nil)
		if name != "" {
			req.Header.Set("Cookie", name+"="+value)
		}
		return req
	}

	value, hash, err := b.issue(withCookie(b.name, held))
	if err != nil || value != held || !bytes.Equal(hash, opaquetoken.Hash(held)) {
		t.Fatalf("issue with a held cookie = %q, %v", value, err)
	}
	if !bytes.Equal(b.hash(withCookie(b.name, held)), opaquetoken.Hash(held)) {
		t.Fatal("the held cookie does not hash to what was stored")
	}

	for name, req := range map[string]*http.Request{
		"no cookie":        withCookie("", ""),
		"another prefix":   withCookie(b.name, "soa_"+held[len(browserPrefix):]),
		"cut short":        withCookie(b.name, held[:len(held)-1]),
		"without __Host-":  withCookie(browserCookieBase, held),
		"another cookie":   withCookie("so_session", held),
		"empty":            withCookie(b.name, ""),
		"only the prefix":  withCookie(b.name, browserPrefix),
		"padded with junk": withCookie(b.name, held+"x"),
	} {
		if got := b.hash(req); got != nil {
			t.Errorf("%s: hash = %x, want none", name, got)
		}
		value, hash, err := b.issue(req)
		if err != nil || value == held || !opaquetoken.Shaped(value, browserPrefix) || !bytes.Equal(hash, opaquetoken.Hash(value)) {
			t.Errorf("%s: issue = %q, %v, want a fresh value", name, value, err)
		}
	}
}

func TestSameBrowserNeedsTheStoredHash(t *testing.T) {
	stored := opaquetoken.Hash("sow_a")
	cases := map[string]struct {
		stored, presented []byte
		want              bool
	}{
		"same":              {stored, opaquetoken.Hash("sow_a"), true},
		"other":             {stored, opaquetoken.Hash("sow_b"), false},
		"none presented":    {stored, nil, false},
		"none stored":       {nil, nil, false},
		"empty both":        {[]byte{}, []byte{}, false},
		"prefix of the one": {stored, stored[:16], false},
	}
	for name, c := range cases {
		if got := sameBrowser(c.stored, c.presented); got != c.want {
			t.Errorf("%s: sameBrowser = %v, want %v", name, got, c.want)
		}
	}
}
