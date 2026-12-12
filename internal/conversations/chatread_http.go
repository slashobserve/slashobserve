package conversations

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/conversations/digest"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

type chatMessagesJSON struct {
	ChatID   string            `json:"chat_id"`
	ReadOnly bool              `json:"read_only"`
	Messages []chatMessageJSON `json:"messages"`
	httpapi.Page
}

type chatMessageJSON struct {
	ID        string                 `json:"id"`
	Kind      string                 `json:"kind"`
	Body      string                 `json:"body"`
	Actor     actor.JSON             `json:"actor"`
	CreatedAt string                 `json:"created_at"`
	EditedAt  *string                `json:"edited_at"`
	Context   any                    `json:"context"`
	Run       *chatMessageRunJSON    `json:"run"`
	Thread    *chatMessageThreadJSON `json:"thread"`
	Reactions []reactionJSON         `json:"reactions"`
}

type chatMessageRunJSON struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	State string `json:"state"`
}

type chatMessageThreadJSON struct {
	Replies     int            `json:"replies"`
	LastReplyAt *string        `json:"last_reply_at"`
	ResolvedAt  *string        `json:"resolved_at"`
	Digest      *digest.Digest `json:"digest"`
	QueuedTurn  any            `json:"queued_turn"`
}

func (th *Threads) chatMessages(c *gin.Context) {
	id, err := db.ParseUUID(c.Param("id"))
	if err != nil {
		httpapi.AbortError(c, http.StatusNotFound, "not_found", revisions.ErrChatNotFound.Error())
		return
	}
	page, ok := httpapi.PageParamsUpTo(c, DefaultChatMessages, MaxChatMessages)
	if !ok {
		return
	}
	read, err := th.service.ChatMessages(c.Request.Context(), httpapi.Caller(c), id, page.Limit, page.Cursor)
	switch {
	case errors.Is(err, revisions.ErrChatNotFound):
		httpapi.AbortError(c, http.StatusNotFound, "not_found", err.Error())
		return
	case errors.Is(err, ErrInvalidCursor):
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	case err != nil:
		th.fail(c, "read chat messages", err)
		return
	}
	c.JSON(http.StatusOK, NewChatMessagesJSON(read))
}

func NewChatMessagesJSON(p ChatMessagesPage) any {
	out := chatMessagesJSON{ChatID: p.ChatID, ReadOnly: p.ReadOnly, Messages: make([]chatMessageJSON, 0, len(p.Messages)), Page: httpapi.NewPage(p.NextCursor, p.Total)}
	for _, m := range p.Messages {
		j := chatMessageJSON{
			ID: m.ID, Kind: m.Kind, Body: m.Body, Actor: m.Author.JSON(), CreatedAt: httpapi.FormatTime(m.CreatedAt),
			EditedAt: formatOptional(m.EditedAt), Context: m.Context, Reactions: newReactionsJSON(m.Reactions),
		}
		if m.Run != nil {
			j.Run = &chatMessageRunJSON{ID: m.Run.ID, Kind: m.Run.Kind, State: m.Run.State}
		}
		if m.Thread != nil {
			j.Thread = &chatMessageThreadJSON{
				Replies: m.Thread.Replies, LastReplyAt: formatOptional(m.Thread.LastReplyAt), ResolvedAt: formatOptional(m.Thread.ResolvedAt), Digest: m.Thread.Digest,
			}
			if m.Thread.QueuedTurn != nil {
				j.Thread.QueuedTurn = m.Thread.QueuedTurn.JSON()
			}
		}
		out.Messages = append(out.Messages, j)
	}
	return out
}

func formatOptional(t *time.Time) *string {
	if t == nil {
		return nil
	}
	at := httpapi.FormatTime(*t)
	return &at
}
