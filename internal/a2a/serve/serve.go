package serve

import (
	"context"
	"errors"
	"iter"
	"net/http"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2asrv"

	"github.com/slashobserve/slashobserve/internal/a2a"
)

const (
	JSONRPCPath = "/a2a"
	RESTPath    = "/a2a/v1"
)

var (
	ErrInvalid            = errors.New("a2a serve: invalid request")
	ErrForbidden          = errors.New("a2a serve: not allowed")
	ErrUnsupportedContent = errors.New("a2a serve: unsupported content")
)

type Message struct {
	ContextID string
	TaskID    string
	Text      string
	Data      []a2a.Data
	Push      *PushConfig
}

type PushConfig struct {
	ID          string
	TaskID      string
	URL         string
	Token       string
	Scheme      string
	Credentials string
}

type Part struct {
	Text string
	URL  string
	Data *a2a.Data
}

type Artifact struct {
	ID    string
	Name  string
	Parts []Part
}

type Task struct {
	ID        string
	ContextID string
	State     a2a.State
	At        time.Time
	Message   string
	Artifacts []Artifact
}

type StatusUpdate struct {
	TaskID    string
	ContextID string
	State     a2a.State
	At        time.Time
	Message   string
}

type ArtifactUpdate struct {
	TaskID    string
	ContextID string
	Artifact  Artifact
	Append    bool
	Last      bool
}

type Event struct {
	Task     *Task
	Status   *StatusUpdate
	Artifact *ArtifactUpdate
}

type ListQuery struct {
	ContextID        string
	State            a2a.State
	After            time.Time
	PageSize         int
	PageToken        string
	IncludeArtifacts bool
}

type TaskPage struct {
	Tasks         []Task
	Total         int
	NextPageToken string
}

type Tasks interface {
	Start(ctx context.Context, m Message) (Task, error)
	Continue(ctx context.Context, m Message) (Task, error)
	Get(ctx context.Context, taskID string) (Task, error)
	List(ctx context.Context, q ListQuery) (TaskPage, error)
	Cancel(ctx context.Context, taskID string) (Task, error)
	Subscribe(ctx context.Context, taskID string) iter.Seq2[Event, error]
	SetPush(ctx context.Context, cfg PushConfig) (PushConfig, error)
	GetPush(ctx context.Context, taskID, id string) (PushConfig, error)
	ListPush(ctx context.Context, taskID string) ([]PushConfig, error)
	DeletePush(ctx context.Context, taskID, id string) error
}

type Handlers struct {
	JSONRPC http.Handler
	REST    http.Handler
}

func New(tasks Tasks) Handlers {
	handler := &a2asrv.InterceptedHandler{
		Handler:      &requestHandler{tasks: tasks},
		Interceptors: []a2asrv.CallInterceptor{a2asrv.NewErrorSanitizer()},
	}
	return Handlers{
		JSONRPC: a2asrv.NewJSONRPCHandler(handler),
		REST:    http.StripPrefix(RESTPath, a2asrv.NewRESTHandler(handler)),
	}
}
