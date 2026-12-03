package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/spf13/cobra"
)

type sharedAnswer struct {
	ThreadID  string `json:"thread_id"`
	MessageID string `json:"message_id"`
	Replayed  bool   `json:"replayed"`
}

type shareTarget struct {
	thread      string
	observation string
	note        string
}

func (t shareTarget) fields() (map[string]string, error) {
	if t.thread != "" && t.observation != "" {
		return nil, usagef("--thread excludes --observation")
	}
	out := map[string]string{}
	for field, raw := range map[string]string{"thread_id": t.thread, "observation_id": t.observation} {
		if raw == "" {
			continue
		}
		id, err := parseID(raw)
		if err != nil {
			return nil, err
		}
		out[field] = id
	}
	if t.note != "" {
		out["note"] = t.note
	}
	return out, nil
}

func (a *app) shareAnswerCommand() *cobra.Command {
	var target shareTarget
	var preview bool
	cmd := &cobra.Command{
		Use:   "share-answer <request-id>",
		Short: "Share the answer of a private question in a comment thread",
		Long:  "share-answer shows the answer of a private question (observe investigate --private) to everyone who can read the dashboard or observation it was about.\nIt opens a comment thread there with your question and the agent's answer, and on an observation it also writes the answer onto the page; --thread adds both to that thread instead, and --note adds one line of yours before the question.\nA question asked on Home, about nothing, is shared only into an observation you can comment in: --observation adds both to its page thread, and --thread to a thread on an observation.\n--preview prints what the share would make readable and shares nothing.\nThe request and the rest of its chat stay yours. Only the person who asked can share it, and running it again prints the same thread.\nAn answer whose run read data only Admins can query, such as the audit trail, is shared only on a dashboard or observation in a folder only Admins can read; anywhere else the server refuses it with restricted_answer.",
		Args:  exactArgs(1, "one request id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if preview {
				return a.runSharePreview(cmd, args[0], target)
			}
			return a.runShareAnswer(cmd, args[0], target)
		},
	}
	cmd.Flags().StringVar(&target.thread, "thread", "", "the id of a thread on the same dashboard or observation to add the question and answer to")
	cmd.Flags().StringVar(&target.observation, "observation", "", "for a question asked on Home: the id of the observation whose page thread gets the question and answer")
	cmd.Flags().StringVar(&target.note, "note", "", "one line of plain text, at most 500 characters, posted before the question")
	cmd.Flags().BoolVar(&preview, "preview", false, "print what the share would make readable, and share nothing")
	return cmd
}

func (a *app) runShareAnswer(cmd *cobra.Command, rawID string, target shareTarget) error {
	id, err := parseID(rawID)
	if err != nil {
		return err
	}
	fields, err := target.fields()
	if err != nil {
		return err
	}
	var payload []byte
	if len(fields) > 0 {
		if payload, err = json.Marshal(fields); err != nil {
			return err
		}
	}
	c, err := a.newClient()
	if err != nil {
		return err
	}
	data, err := c.do(cmd.Context(), http.MethodPost, "observe/"+id+"/share", nil, payload)
	if err != nil {
		return shareAnswerError(err, id)
	}
	shared, err := decode[sharedAnswer](data)
	if err != nil {
		return err
	}
	out := a.output()
	if a.json {
		out.body(data)
		return nil
	}
	if shared.Replayed {
		out.line("Already shared in thread %s", text(shared.ThreadID))
		return nil
	}
	out.line("Shared in thread %s", text(shared.ThreadID))
	return nil
}

func shareAnswerError(err error, id string) error {
	var api *apiError
	if !errors.As(err, &api) {
		return err
	}
	switch {
	case api.status == http.StatusConflict && api.code == "no_answer":
		return fmt.Errorf("request %s has not finished with an answer to share", id)
	case api.status == http.StatusConflict && api.code == "not_shareable":
		return fmt.Errorf("request %s is not a private question about a dashboard or an observation, so there is nothing to share", id)
	case api.status == http.StatusConflict && api.code == "already_shared":
		return fmt.Errorf("request %s is already shared; observe status %s names its thread", id, id)
	case api.status == http.StatusNotFound:
		return fmt.Errorf("request %s was not found, or it is not yours: only the person who asked can share its answer", id)
	}
	return err
}

type sharePreview struct {
	Question string `json:"question"`
	From     string `json:"from"`
	To       string `json:"to"`
	Target   struct {
		Kind      string  `json:"kind"`
		ID        string  `json:"id"`
		ThreadID  *string `json:"thread_id"`
		NewThread bool    `json:"new_thread"`
		OnThePage bool    `json:"on_the_page"`
	} `json:"target"`
	Shared struct {
		Title    string            `json:"title"`
		Claims   []json.RawMessage `json:"claims"`
		Evidence []struct {
			ID          string   `json:"id"`
			Title       string   `json:"title"`
			Datasources []string `json:"datasources"`
		} `json:"evidence"`
		Checked []string `json:"checked"`
	} `json:"shared"`
	NotShared  []string `json:"not_shared"`
	Restricted *struct {
		Code                 string   `json:"code"`
		Datasources          []string `json:"datasources"`
		Refused              bool     `json:"refused"`
		ReadersWithoutAccess int      `json:"readers_without_access"`
	} `json:"restricted"`
}

func (a *app) runSharePreview(cmd *cobra.Command, rawID string, target shareTarget) error {
	id, err := parseID(rawID)
	if err != nil {
		return err
	}
	fields, err := target.fields()
	if err != nil {
		return err
	}
	delete(fields, "note")
	query := url.Values{}
	for field, value := range fields {
		query.Set(field, value)
	}
	data, err := a.fetch(cmd.Context(), "observe/"+id+"/share-preview", query)
	if err != nil {
		return shareAnswerError(err, id)
	}
	out := a.output()
	return render(out, data, func(p sharePreview) error {
		printSharePreview(out, p)
		return nil
	})
}

func printSharePreview(out *output, p sharePreview) {
	thread := "a new thread"
	if p.Target.ThreadID != nil && !p.Target.NewThread {
		thread = "thread " + text(*p.Target.ThreadID)
	}
	out.fields([][2]string{
		{"Question", firstLine(p.Question)},
		{"Window", text(p.From) + " to " + text(p.To)},
		{"Shared on", text(p.Target.Kind) + " " + text(p.Target.ID) + ", in " + thread},
		{"On the page", yesNo(p.Target.OnThePage)},
		{"Answer", firstLine(p.Shared.Title)},
		{"Claims", strconv.Itoa(len(p.Shared.Claims))},
		{"Checked", joinedOrDash(p.Shared.Checked)},
		{"Stays private", joinedOrDash(p.NotShared)},
	})
	if len(p.Shared.Evidence) > 0 {
		rows := make([][]string, 0, len(p.Shared.Evidence))
		for _, e := range p.Shared.Evidence {
			rows = append(rows, []string{text(e.ID), joinedOrDash(e.Datasources), firstLine(e.Title)})
		}
		out.line("")
		out.table([]string{"EVIDENCE", "DATASOURCES", "TITLE"}, rows)
	}
	if r := p.Restricted; r != nil {
		out.line("")
		reads := "The run read data only Admins can query"
		if len(r.Datasources) > 0 {
			reads = "The evidence reads " + joinedOrDash(r.Datasources) + ", which only Admins can query"
		}
		if r.Refused {
			out.line("%s, so the share would be refused with %s; keep the answer in the chat, or share it where only Admins read.", reads, text(r.Code))
		} else {
			out.line("%s; %d people in the thread are not Admins.", reads, r.ReadersWithoutAccess)
		}
	}
}
