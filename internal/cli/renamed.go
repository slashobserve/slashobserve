package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

const oldNameKey = "old-name"

// cobra sets CalledAs only on the command it runs, so a renamed parent is found in the raw words.
func (a *app) noteOldNames(cmd *cobra.Command, _ []string) {
	var path []*cobra.Command
	for c := cmd; c.HasParent(); c = c.Parent() {
		path = append([]*cobra.Command{c}, path...)
	}
	words, rest, renamed := []string{"observe"}, a.args, false
	for _, c := range path {
		i := slices.IndexFunc(rest, func(w string) bool { return w == c.Name() || c.HasAlias(w) })
		if i < 0 {
			return
		}
		renamed = renamed || rest[i] == c.Annotations[oldNameKey]
		words, rest = append(words, rest[i]), rest[i+1:]
	}
	if renamed {
		_, _ = fmt.Fprintf(a.std.Err, "%s is now %s; the old name works until v0.1.9\n", strings.Join(words, " "), cmd.CommandPath())
	}
}
