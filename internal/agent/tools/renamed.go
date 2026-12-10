package tools

import (
	"bytes"
	"slices"
	"strings"
)

type renamed struct{ old, current string }

var renamedTools = []renamed{
	{"create_comment", nameOpenThread},
	{"list_comments", nameListThreads},
	{"resolve_comment", nameResolveThread},
	{"reopen_comment", nameReopenThread},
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
