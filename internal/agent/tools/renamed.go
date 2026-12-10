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

func (r *Registry) currentName(name string) string {
	if current, ok := r.renamed[name]; ok {
		return current
	}
	return name
}
