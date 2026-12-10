package a2a

import (
	"context"
	"errors"
	"iter"
	"net/http"
	"time"

	wire "github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/slashobserve/slashobserve/internal/egress"
)

const tokenTimeout = 30 * time.Second

type AuthKind string

const (
	AuthNone                    AuthKind = ""
	AuthBearer                  AuthKind = "bearer"
	AuthAPIKey                  AuthKind = "api_key"
	AuthOAuth2ClientCredentials AuthKind = "oauth2_client_credentials" //nolint:gosec // an auth kind, not a credential
)

type Auth struct {
	Kind     AuthKind
	Secret   string
	ClientID string
}

type Options struct {
	Auth         Auth
	AllowPrivate bool
}

type client struct {
	c *a2aclient.Client
}

func Dial(ctx context.Context, out *egress.Client, card Card, opts Options) (Agent, error) {
	if card.doc == nil || card.iface == nil {
		return nil, ErrInvalidCard
	}
	trip := tripper(out, opts.AllowPrivate)
	httpClient := &http.Client{Transport: trip, CheckRedirect: refuseRedirect}
	creds, err := credentials(card.doc, opts.Auth, trip)
	if err != nil {
		return nil, err
	}
	doc := *card.doc
	doc.SupportedInterfaces = []*wire.AgentInterface{card.iface}
	c, err := a2aclient.NewFactory(
		a2aclient.WithDefaultsDisabled(),
		a2aclient.WithJSONRPCTransport(httpClient),
		a2aclient.WithRESTTransport(httpClient),
		a2aclient.WithCallInterceptors(creds),
	).CreateFromCard(ctx, &doc)
	if err != nil {
		return nil, ErrNoSupportedBinding
	}
	return client{c: c}, nil
}

func tripper(out *egress.Client, allowPrivate bool) http.RoundTripper {
	if allowPrivate {
		return out.PrivateCallTripper()
	}
	return out.CallTripper()
}

func refuseRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

type header struct {
	a2aclient.PassthroughInterceptor
	value func() (name, value string, err error)
}

func (h header) Before(ctx context.Context, req *a2aclient.Request) (context.Context, any, error) {
	if h.value == nil {
		return ctx, nil, nil
	}
	name, value, err := h.value()
	if err != nil {
		return ctx, nil, err
	}
	req.ServiceParams.Append(name, value)
	return ctx, nil, nil
}

func credentials(doc *wire.AgentCard, auth Auth, trip http.RoundTripper) (header, error) {
	switch auth.Kind {
	case AuthNone:
		return header{}, nil
	case AuthBearer:
		return fixed("Authorization", "Bearer "+auth.Secret), nil
	case AuthAPIKey:
		for _, scheme := range doc.SecuritySchemes {
			if key, ok := scheme.(wire.APIKeySecurityScheme); ok && key.Name != "" &&
				(key.Location == wire.APIKeySecuritySchemeLocationHeader || key.Location == "") {
				return fixed(key.Name, auth.Secret), nil
			}
		}
	case AuthOAuth2ClientCredentials:
		for _, scheme := range doc.SecuritySchemes {
			oauth, ok := scheme.(wire.OAuth2SecurityScheme)
			if !ok {
				continue
			}
			if flow, ok := oauth.Flows.(wire.ClientCredentialsOAuthFlow); ok && flow.TokenURL != "" {
				return tokens(flow.TokenURL, auth, trip), nil
			}
		}
	}
	return header{}, ErrNoAuthScheme
}

func fixed(name, value string) header {
	return header{value: func() (string, string, error) { return name, value, nil }}
}

func tokens(tokenURL string, auth Auth, trip http.RoundTripper) header {
	cfg := clientcredentials.Config{ClientID: auth.ClientID, ClientSecret: auth.Secret, TokenURL: tokenURL}
	httpClient := &http.Client{Transport: trip, CheckRedirect: refuseRedirect, Timeout: tokenTimeout}
	source := cfg.TokenSource(context.WithValue(context.Background(), oauth2.HTTPClient, httpClient))
	return header{value: func() (string, string, error) {
		tok, err := source.Token()
		if err != nil {
			return "", "", tokenError(err)
		}
		return "Authorization", "Bearer " + tok.AccessToken, nil
	}}
}

func tokenError(err error) error {
	if cause := egressCause(err); cause != nil {
		return errors.Join(ErrUnreachable, cause)
	}
	return ErrUnauthenticated
}

func egressCause(err error) error {
	var hostErr *egress.HostError
	if errors.As(err, &hostErr) {
		return hostErr
	}
	for _, sentinel := range []error{egress.ErrBlockedAddress, egress.ErrNotAllowed, egress.ErrInvalidURL} {
		if errors.Is(err, sentinel) {
			return sentinel
		}
	}
	return nil
}

var wireErrors = []struct{ from, to error }{
	{wire.ErrUnauthenticated, ErrUnauthenticated},
	{wire.ErrUnauthorized, ErrUnauthenticated},
	{wire.ErrTaskNotFound, ErrTaskNotFound},
	{wire.ErrTaskNotCancelable, ErrNotCancelable},
	{wire.ErrPushNotificationNotSupported, ErrPushNotSupported},
	{wire.ErrUnsupportedOperation, ErrUnsupported},
	{wire.ErrMethodNotFound, ErrUnsupported},
}

func classify(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, ErrUnauthenticated), errors.Is(err, ErrUnreachable):
		return err
	}
	if cause := egressCause(err); cause != nil {
		return errors.Join(ErrUnreachable, cause)
	}
	for _, m := range wireErrors {
		if errors.Is(err, m.from) {
			return m.to
		}
	}
	return ErrFailed
}

func (c client) Send(ctx context.Context, m Message) (Task, error) {
	req := &wire.SendMessageRequest{Message: m.wire(), Config: &wire.SendMessageConfig{ReturnImmediately: true}}
	if m.Push != nil {
		req.Config.PushConfig = m.Push.wire(m.TaskID)
	}
	res, err := c.c.SendMessage(ctx, req)
	if err != nil {
		return Task{}, classify(err)
	}
	switch v := res.(type) {
	case *wire.Task:
		return taskOf(v), nil
	case *wire.Message:
		return replyTask(v), nil
	}
	return Task{}, ErrFailed
}

func (c client) Stream(ctx context.Context, m Message) iter.Seq2[Event, error] {
	req := &wire.SendMessageRequest{Message: m.wire()}
	if m.Push != nil {
		req.Config = &wire.SendMessageConfig{PushConfig: m.Push.wire(m.TaskID)}
	}
	return func(yield func(Event, error) bool) {
		for ev, err := range c.c.SendStreamingMessage(ctx, req) {
			if err != nil {
				yield(Event{}, classify(err))
				return
			}
			if !yield(eventOf(ev), nil) {
				return
			}
		}
	}
}

func (c client) Get(ctx context.Context, taskID string) (Task, error) {
	none := 0
	t, err := c.c.GetTask(ctx, &wire.GetTaskRequest{ID: wire.TaskID(taskID), HistoryLength: &none})
	if err != nil {
		return Task{}, classify(err)
	}
	return taskOf(t), nil
}

func (c client) Cancel(ctx context.Context, taskID string) (Task, error) {
	t, err := c.c.CancelTask(ctx, &wire.CancelTaskRequest{ID: wire.TaskID(taskID)})
	if err != nil {
		return Task{}, classify(err)
	}
	return taskOf(t), nil
}

func (c client) SetPush(ctx context.Context, taskID string, p Push) error {
	_, err := c.c.CreateTaskPushConfig(ctx, p.wire(taskID))
	return classify(err)
}
