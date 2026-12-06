package revisions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/usertext"
)

var (
	ErrNoAnswer        = errors.New("the request has no answer to save")
	ErrNoAnswerToShare = errors.New("the request has not finished with an answer to share")
	ErrNotShareable    = errors.New("only a private question or investigation asked in a chat can be shared, and one asked on Home only into an observation")
	ErrShareThread     = errors.New("thread_id must be a thread you can comment in, on the dashboard or observation the question was about")
	ErrAlreadyShared   = errors.New("the answer is already shared; withdraw the share to share it elsewhere")
	ErrShareNoteLong   = fmt.Errorf("note and the question together must be at most %d characters; shorten the note", MaxPromptRunes)
)

const MaxShareNoteRunes = 500

func CheckShareNote(note *string) (string, error) {
	if note == nil {
		return "", nil
	}
	return usertext.Clean("note", *note, usertext.Line(MaxShareNoteRunes))
}

type ShareTargetError struct{ Message string }

func (e *ShareTargetError) Error() string { return e.Message }

func (e *ShareTargetError) Is(target error) bool { return target == ErrShareThread }

type SavedAnswer struct {
	ObservationID string
	Outcome       string
}

const (
	AnswerCreated   = "created"
	AnswerKept      = "kept"
	AnswerUnchanged = "unchanged"
)

type AnswerSaver func(ctx context.Context, by auth.Principal, requestID pgtype.UUID) (SavedAnswer, error)

type savedAnswerJSON struct {
	ObservationID string `json:"observation_id"`
	URL           string `json:"url"`
	Replayed      bool   `json:"replayed"`
	Outcome       string `json:"outcome"`
}

func (h *ObserveHandler) saveAnswer(c *gin.Context) {
	id, ok := httpapi.UUIDParam(c, "id")
	if !ok {
		return
	}
	ctx, caller := c.Request.Context(), httpapi.Caller(c)
	idAttr := slog.String("agent_request_id", id.String())
	row, err := h.service.GetObserve(ctx, id, caller)
	if err == nil && !isRequester(row, caller) {
		err = ErrRequestNotFound
	}
	var saved SavedAnswer
	if err == nil {
		saved, err = h.opts.SaveAnswer(ctx, caller, row.ID)
	}
	if errors.Is(err, ErrNoAnswer) {
		httpapi.AbortError(c, http.StatusConflict, "no_answer", ErrNoAnswer.Error())
		return
	}
	if err != nil {
		h.failBuild(c, "save agent request answer as observation", err, idAttr)
		return
	}
	status := http.StatusOK
	if saved.Outcome == AnswerCreated {
		status = http.StatusCreated
	}
	c.JSON(status, savedAnswerJSON{ObservationID: saved.ObservationID, URL: h.opts.ObservationURL(c.Request.Context(), saved.ObservationID), Replayed: saved.Outcome == AnswerUnchanged, Outcome: saved.Outcome})
}

type SharedAnswer struct {
	ThreadID  string
	MessageID string
	Replayed  bool
}

type ShareTarget struct {
	ThreadID      pgtype.UUID
	ObservationID pgtype.UUID
}

type AnswerSharer func(ctx context.Context, by auth.Principal, requestID pgtype.UUID, target ShareTarget, note string) (SharedAnswer, error)

type SharePreviewer func(ctx context.Context, by auth.Principal, requestID pgtype.UUID, target ShareTarget) (json.RawMessage, error)

type shareAnswerRequest struct {
	ThreadID      *string `json:"thread_id"`
	ObservationID *string `json:"observation_id"`
	Note          *string `json:"note"`
}

func shareTargetOf(threadID, observationID *string) (ShareTarget, string, bool) {
	var out ShareTarget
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
			return ShareTarget{}, f.name + " must be a UUID", false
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

func (h *ObserveHandler) previewShare(c *gin.Context) {
	id, ok := httpapi.UUIDParam(c, "id")
	if !ok {
		return
	}
	target, problem, ok := shareTargetOf(optionalQuery(c, "thread_id"), optionalQuery(c, "observation_id"))
	if !ok {
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", problem)
		return
	}
	ctx, caller := c.Request.Context(), httpapi.Caller(c)
	row, err := h.service.GetObserve(ctx, id, caller)
	if err == nil && !isRequester(row, caller) {
		err = ErrRequestNotFound
	}
	var preview json.RawMessage
	if err == nil {
		preview, err = h.opts.PreviewShare(ctx, caller, row.ID, target)
	}
	if err != nil {
		if !failShare(c, err) {
			h.failBuild(c, "preview agent request answer share", err, slog.String("agent_request_id", id.String()))
		}
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", preview)
}

type sharedAnswerJSON struct {
	ThreadID  string `json:"thread_id"`
	MessageID string `json:"message_id"`
	Replayed  bool   `json:"replayed"`
}

func (h *ObserveHandler) shareAnswer(c *gin.Context) {
	id, ok := httpapi.UUIDParam(c, "id")
	if !ok {
		return
	}
	var req shareAnswerRequest
	if !decodeOptionalBody(c, &req, maxRequestBytes) {
		return
	}
	target, problem, ok := shareTargetOf(req.ThreadID, req.ObservationID)
	if !ok {
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", problem)
		return
	}
	note, err := CheckShareNote(req.Note)
	if err != nil {
		httpapi.AbortText(c, http.StatusBadRequest, "invalid_request", err)
		return
	}
	ctx, caller := c.Request.Context(), httpapi.Caller(c)
	row, err := h.service.GetObserve(ctx, id, caller)
	if err == nil && !isRequester(row, caller) {
		err = ErrRequestNotFound
	}
	var shared SharedAnswer
	if err == nil {
		shared, err = h.opts.ShareAnswer(ctx, caller, row.ID, target, note)
	}
	if err != nil {
		if !failShare(c, err) {
			h.failBuild(c, "share agent request answer", err, slog.String("agent_request_id", id.String()))
		}
		return
	}
	status := http.StatusCreated
	if shared.Replayed {
		status = http.StatusOK
	}
	c.JSON(status, sharedAnswerJSON(shared))
}

func failShare(c *gin.Context, err error) bool {
	var target *ShareTargetError
	switch {
	case errors.As(err, &target):
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_thread", target.Message)
	case errors.Is(err, ErrAlreadyShared):
		httpapi.AbortError(c, http.StatusConflict, "already_shared", err.Error())
	case errors.Is(err, ErrNoAnswerToShare):
		httpapi.AbortError(c, http.StatusConflict, "no_answer", err.Error())
	case errors.Is(err, ErrNotShareable):
		httpapi.AbortError(c, http.StatusConflict, "not_shareable", err.Error())
	case errors.Is(err, ErrShareThread):
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_thread", err.Error())
	case errors.Is(err, ErrShareNoteLong):
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", err.Error())
	case folders.AbortRestricted(c, err):
	default:
		return false
	}
	return true
}
