package conversations

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/usertext"
)

const (
	MaxShareNoteRunes  = 500
	MessageShareThread = "thread_id must be a thread you can comment in, on the dashboard or observation the question was about"
)

type SharePreviewer func(ctx context.Context, by auth.Principal, in ShareInput) (json.RawMessage, error)

func CheckShareNote(note *string) (string, error) {
	if note == nil {
		return "", nil
	}
	return usertext.Clean("note", *note, usertext.Line(MaxShareNoteRunes))
}

type shareAnswerRequest struct {
	ThreadID      *string `json:"thread_id"`
	ObservationID *string `json:"observation_id"`
	Note          *string `json:"note"`
}

type sharedAnswerJSON struct {
	ThreadID  string `json:"thread_id"`
	MessageID string `json:"message_id"`
	Replayed  bool   `json:"replayed"`
}

func shareInputOf(runID pgtype.UUID, threadID, observationID *string) (ShareInput, string, bool) {
	out := ShareInput{RunID: runID}
	for _, f := range []struct {
		name string
		raw  *string
		into *pgtype.UUID
	}{{"thread_id", threadID, &out.ThreadID}, {"observation_id", observationID, &out.ObservationID}} {
		if f.raw == nil {
			continue
		}
		parsed, err := db.ParseUUID(*f.raw)
		if err != nil {
			return ShareInput{}, f.name + " must be a UUID", false
		}
		*f.into = parsed
	}
	return out, "", true
}

func optionalQuery(c *gin.Context, name string) *string {
	if v, ok := c.GetQuery(name); ok {
		return &v
	}
	return nil
}

func (th *Threads) previewShare(c *gin.Context) {
	id, ok := httpapi.UUIDParam(c, "id")
	if !ok {
		return
	}
	in, problem, ok := shareInputOf(id, optionalQuery(c, "thread_id"), optionalQuery(c, "observation_id"))
	if !ok {
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", problem)
		return
	}
	preview, err := th.preview(c.Request.Context(), httpapi.Caller(c), in)
	if err != nil {
		th.failShare(c, "preview agent request answer share", err)
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", preview)
}

func (th *Threads) shareAnswer(c *gin.Context) {
	id, ok := httpapi.UUIDParam(c, "id")
	if !ok {
		return
	}
	var req shareAnswerRequest
	if !httpapi.DecodeOptionalBody(c, &req, maxCommentRequestBytes) {
		return
	}
	in, problem, ok := shareInputOf(id, req.ThreadID, req.ObservationID)
	if !ok {
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", problem)
		return
	}
	var err error
	if in.Note, err = CheckShareNote(req.Note); err != nil {
		httpapi.AbortText(c, http.StatusBadRequest, "invalid_request", err)
		return
	}
	shared, err := th.service.ShareRun(c.Request.Context(), httpapi.Caller(c), in)
	if err != nil {
		th.failShare(c, "share agent request answer", err)
		return
	}
	status := http.StatusCreated
	if shared.Replayed {
		status = http.StatusOK
	}
	c.JSON(status, sharedAnswerJSON{ThreadID: shared.Thread.ID, MessageID: shared.Message.ID, Replayed: shared.Replayed})
}

func (th *Threads) failShare(c *gin.Context, action string, err error) {
	var invalid *InvalidInputError
	wrongThread := errors.As(err, &invalid) && invalid.Code == CodeWrongThread
	switch {
	case errors.Is(err, ErrAlreadyShared):
		httpapi.AbortError(c, http.StatusConflict, "already_shared", err.Error())
	case wrongThread && !errors.Is(err, ErrNotFound):
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_thread", invalid.Message)
	case errors.Is(err, ErrRunNotFound), errors.Is(err, ErrTargetNotFound):
		httpapi.AbortError(c, http.StatusNotFound, "not_found", ErrRunNotFound.Error())
	case errors.Is(err, ErrNoteTooLong):
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, ErrNoAnswer):
		httpapi.AbortError(c, http.StatusConflict, "no_answer", err.Error())
	case errors.Is(err, ErrNotShareable):
		httpapi.AbortError(c, http.StatusConflict, "not_shareable", err.Error())
	case errors.Is(err, ErrNotFound), wrongThread:
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_thread", MessageShareThread)
	default:
		th.fail(c, action, err)
	}
}
