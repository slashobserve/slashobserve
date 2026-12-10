package tools

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/conversations"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/findings"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/links"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

const (
	nameSaveRunAnswer = "save_run_answer"
	nameShareAnswer   = "share_answer"

	codeNoAnswer     = "no_answer"
	codeNotShareable = "not_shareable"
	codeWrongThread  = "invalid_thread"

	descSaveRunAnswer = "Save the answer of a run as an observation: a plain question asked in chat or in a comment is answered in the chat only, and this files that answer as an observation, with its text and evidence, in the folder of the dashboard it was about, else in your default folder. Only the one who asked may. An answer whose run read data only Admins can query, such as the audit trail, is saved in the folder of the dashboard or observation it was about when only Admins can read that folder, else in the built-in Audit folder, and is refused with restricted_answer when neither is one only Admins can read. Returns the observation id, url and outcome: created, kept when the answer was only shown on an observation's page through a thread share and now stays there after a withdraw, or unchanged with replayed true for a repeat call."

	descShareAnswer = "Share the answer of a private question with the people who can read what it was about. A question asked with start_run kind ask, or an investigation started in a chat without an observation, is read only by you and Admins; this posts the question and the agent's answer or finding with its evidence, never the rest of the chat or the hypothesis ledger, as a new comment thread on that dashboard or observation, at the same panel or block, and on an observation also writes the answer onto the page. With thread_id it adds both to that thread instead, which must be on the same dashboard or observation. A question asked on Home, about nothing, is shared only into an observation you can comment in: give observation_id, or thread_id of a thread on one; nothing is written onto that page. Only the one who asked may, once the run has an answer; you need Comment there, and an answer whose evidence reads a datasource only Admins can query, or whose run read one such as the audit trail, can only be shared where only Admins can read (restricted_answer otherwise). note adds one line of yours before the question. A repeat call returns the same thread with replayed true."

	schemaShareAnswer = `{"type":"object","properties":{"run_id":{"type":"string","format":"uuid","description":"The run whose answer to share: the id of the request, from get_run or the chat."},"thread_id":{"type":"string","format":"uuid","description":"A comment thread on the same dashboard or observation to add the question and answer to; omit to start a new thread."},"observation_id":{"type":"string","format":"uuid","description":"For a question asked on Home only: the observation whose comments get the question and answer."},"note":{"type":"string","minLength":1,"maxLength":500,"description":"One line of plain text from you, posted before the question in the same comment."}},"required":["run_id"],"additionalProperties":false}`

	schemaSaveRunAnswer = `{"type":"object","properties":{"run_id":{"type":"string","format":"uuid","description":"The run whose answer to save: the id of the request, from get_run or the chat url."}},"required":["run_id"],"additionalProperties":false}`
)

type answerSharedOut struct {
	ThreadID  string `json:"thread_id"`
	MessageID string `json:"message_id"`
	Replayed  bool   `json:"replayed"`
}

type runAnswerSavedOut struct {
	ObservationID string `json:"observation_id"`
	URL           string `json:"url"`
	Replayed      bool   `json:"replayed"`
	Outcome       string `json:"outcome"`
}

func init() { registerEntries((*Registry).runAnswerEntries) }

func (r *Registry) runAnswerEntries() []entry {
	return []entry{
		{Tool{Name: nameSaveRunAnswer, Description: descSaveRunAnswer, InputSchema: json.RawMessage(schemaSaveRunAnswer), MinRole: auth.RoleViewer}, r.saveRunAnswer},
		{Tool{Name: nameShareAnswer, Description: descShareAnswer, InputSchema: json.RawMessage(schemaShareAnswer), MinRole: auth.RoleViewer}, r.shareAnswer},
	}
}

func (r *Registry) saveRunAnswer(ctx context.Context, input json.RawMessage) (Result, error) {
	if r.deps.Findings == nil {
		return Result{}, errFindingsNotConfigured
	}
	var in struct {
		RunID string `json:"run_id"`
	}
	if res, ok := decodeInput(input, &in); !ok {
		return res, nil
	}
	id, err := db.ParseUUID(in.RunID)
	if err != nil {
		return invalid("run_id must be a UUID"), nil
	}
	principal, _ := auth.FromContext(ctx)
	f, outcome, err := r.deps.Findings.SaveAsObservation(ctx, principal, id)
	switch {
	case errors.Is(err, findings.ErrNotFound):
		return toolError(codeNoAnswer, "the run has no answer you can save"), nil
	case errors.Is(err, findings.ErrRequesterOnly):
		return toolError(codeForbiddenRole, "only the one who asked can save the answer"), nil
	case errors.Is(err, folders.ErrForbidden), errors.Is(err, folders.ErrNoAccess):
		return toolError(codeForbiddenRole, roleDeniedMessage), nil
	}
	if res, ok := restrictedRefusal(ctx, err); ok {
		return res, nil
	}
	if err != nil {
		return Result{}, err
	}
	message := "Saved the answer of run " + in.RunID + " as observation " + f.ObservationID
	switch outcome {
	case findings.SaveKept:
		message = "Kept the answer of run " + in.RunID + " in observation " + f.ObservationID + ", where its thread share showed it; withdrawing the share now leaves it there"
	case findings.SaveUnchanged:
		message = "The answer of run " + in.RunID + " is already saved as observation " + f.ObservationID
	}
	res := success(message, runAnswerSavedOut{ObservationID: f.ObservationID, URL: links.Observation(r.deps.Links.For(ctx), f.ObservationID), Replayed: outcome == findings.SaveUnchanged, Outcome: string(outcome)})
	res.Created = []string{f.ObservationID}
	return res, nil
}

func (r *Registry) shareAnswer(ctx context.Context, input json.RawMessage) (Result, error) {
	if r.deps.Threads == nil {
		return Result{}, errCommentsNotConfigured
	}
	var in struct {
		RunID         string  `json:"run_id"`
		ThreadID      *string `json:"thread_id"`
		ObservationID *string `json:"observation_id"`
		Note          *string `json:"note"`
	}
	if res, ok := decodeInput(input, &in); !ok {
		return res, nil
	}
	share := conversations.ShareInput{}
	var err error
	if share.Note, err = revisions.CheckShareNote(in.Note); err != nil {
		return invalid("%s", err.Error()), nil
	}
	if share.RunID, err = db.ParseUUID(in.RunID); err != nil {
		return invalid("run_id must be a UUID"), nil
	}
	if in.ThreadID != nil {
		if share.ThreadID, err = db.ParseUUID(*in.ThreadID); err != nil {
			return invalid("thread_id must be a UUID"), nil
		}
	}
	if in.ObservationID != nil {
		if share.ObservationID, err = db.ParseUUID(*in.ObservationID); err != nil {
			return invalid("observation_id must be a UUID"), nil
		}
	}
	principal, _ := auth.FromContext(ctx)
	shared, err := r.deps.Threads.ShareRun(ctx, principal, share)
	if res, ok := shareRefusal(ctx, err); ok {
		return res, nil
	}
	if err != nil {
		return Result{}, err
	}
	out := answerSharedOut{ThreadID: shared.Thread.ID, MessageID: shared.Message.ID, Replayed: shared.Replayed}
	return success("Shared the answer of run "+in.RunID+" in thread "+out.ThreadID, out), nil
}

func shareRefusal(ctx context.Context, err error) (Result, bool) {
	var wrong *conversations.InvalidInputError
	switch {
	case err == nil:
		return Result{}, false
	case errors.Is(err, conversations.ErrRunNotFound):
		return toolError(codeNotFound, "run not found"), true
	case errors.Is(err, conversations.ErrNoAnswer):
		return toolError(codeNoAnswer, err.Error()), true
	case errors.Is(err, conversations.ErrNoteTooLong):
		return invalid("%s", err.Error()), true
	case errors.Is(err, conversations.ErrNotShareable):
		return toolError(codeNotShareable, err.Error()), true
	case errors.As(err, &wrong) && wrong.Code == conversations.CodeWrongThread:
		return toolError(codeWrongThread, wrong.Message), true
	case errors.Is(err, conversations.ErrNotFound):
		return toolError(codeWrongThread, "thread_id must be a thread you can comment in, on the dashboard or observation the question was about"), true
	case errors.Is(err, conversations.ErrTargetNotFound):
		return toolError(codeNotFound, "the dashboard or observation the question was about no longer exists"), true
	case errors.Is(err, folders.ErrForbidden), errors.Is(err, folders.ErrNoAccess):
		return toolError(codeForbiddenRole, roleDeniedMessage), true
	}
	return restrictedRefusal(ctx, err)
}
