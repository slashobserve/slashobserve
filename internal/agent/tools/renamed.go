package tools

import (
	"bytes"
	"slices"
	"strings"
)

type renamed struct {
	old, current string
	out          func(Result) Result
}

var renamedTools = []renamed{
	{old: "create_comment", current: nameOpenThread},
	{old: "list_comments", current: nameListThreads},
	{old: "resolve_comment", current: nameResolveThread},
	{old: "reopen_comment", current: nameReopenThread},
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

var renamedOf = func() map[string]renamed {
	out := map[string]renamed{}
	for _, row := range renamedTools {
		out[row.old] = row
	}
	return out
}()

func asOldName(asked string, res Result) Result {
	if old, aliased := renamedOf[asked]; aliased && old.out != nil {
		return old.out(res)
	}
	return res
}
