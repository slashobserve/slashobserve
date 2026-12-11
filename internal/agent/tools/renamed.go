package tools

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

type renamed struct {
	old, current string
	in           func(json.RawMessage) json.RawMessage
	out          func(Result) Result
}

var renamedTools = []renamed{
	{old: "create_comment", current: nameOpenThread},
	{old: "list_comments", current: nameListThreads},
	{old: "resolve_comment", current: nameResolveThread},
	{old: "reopen_comment", current: nameReopenThread},
	{old: "reply_to_comment", current: namePostMessage, in: commentIDAsThreadID},
	{old: "save_finding", current: nameSaveAnswer, out: asSavedFinding},
}

func deprecationSentence(current string) string {
	return "Deprecated: this name answers until v0.1.9; use " + current + ". "
}

func (r *Registry) Renamed() []Tool {
	out := make([]Tool, 0, len(renamedTools))
	for _, row := range renamedTools {
		current := r.entries[row.current].tool
		current.Name = row.old
		current.Description = deprecationSentence(row.current) + current.Description
		current.InputSchema = bytes.Clone(current.InputSchema)
		current.AgentInputSchema = bytes.Clone(current.AgentInputSchema)
		current.OutputSchema = bytes.Clone(current.OutputSchema)
		out = append(out, current)
	}
	slices.SortFunc(out, func(a, b Tool) int { return strings.Compare(a.Name, b.Name) })
	return out
}

var currentOf = func() map[string]string {
	out := map[string]string{}
	for _, row := range renamedTools {
		out[row.old] = row.current
	}
	return out
}()

func currentName(name string) string {
	if current, ok := currentOf[name]; ok {
		return current
	}
	return name
}

func currentNames(names []string) []string {
	if names == nil {
		return nil
	}
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = currentName(name)
	}
	return out
}

func asSavedFinding(res Result) Result {
	if a, ok := res.Content.(answerSavedOut); ok {
		res.Content = findingSavedOut{FindingID: a.AnswerID, URL: a.URL, Replayed: a.Replayed, Evidence: a.Evidence, Note: a.Note, Causes: a.Causes}
	}
	return res
}

func commentIDAsThreadID(input json.RawMessage) json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(input, &fields) != nil {
		return input
	}
	id, ok := fields["comment_id"]
	if !ok {
		return input
	}
	if _, has := fields["thread_id"]; !has {
		fields["thread_id"] = id
	}
	delete(fields, "comment_id")
	out, err := json.Marshal(fields)
	if err != nil {
		return input
	}
	return out
}

var renamedOf = func() map[string]renamed {
	out := map[string]renamed{}
	for _, row := range renamedTools {
		out[row.old] = row
	}
	return out
}()

func asCurrentInput(asked string, input json.RawMessage) json.RawMessage {
	if old, aliased := renamedOf[asked]; aliased && old.in != nil {
		return old.in(input)
	}
	return input
}

func asOldName(asked string, res Result) Result {
	if old, aliased := renamedOf[asked]; aliased && old.out != nil {
		return old.out(res)
	}
	return res
}
