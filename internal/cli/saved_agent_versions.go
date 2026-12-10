package cli

import (
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

const maxVersionPage = 100

type savedAgentVersionRow struct {
	Version *int   `json:"version"`
	At      string `json:"at"`
	Actor   struct {
		Name *string `json:"name"`
		Kind string  `json:"kind"`
	} `json:"actor"`
	Changed []string `json:"changed"`
}

type savedAgentVersionsBody struct {
	Versions   []savedAgentVersionRow `json:"versions"`
	NextCursor *string                `json:"next_cursor"`
	TotalCount *int                   `json:"total_count"`
}

func (a *app) agentsVersionsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "versions <saved-agent-id>",
		Short: "List the changes made to a saved agent's definition, newest first",
		Long:  "versions lists each change to the agent's instructions, scope, tools, who it tells, model, budget and triggers added or removed, with who made it and the fields that changed.\nPausing, resuming and switching a trigger are not versions.\nA change made before versions were kept shows no version number.\n--json adds the full definition before and after each change.",
		Args:  exactArgs(1, "one saved agent id"),
		RunE:  a.runAgentsVersions,
	}
	addNumberedPageFlags(cmd, &a.agentVersions, maxVersionPage)
	return cmd
}

func (a *app) runAgentsVersions(cmd *cobra.Command, args []string) error {
	id, err := parseID(args[0])
	if err != nil {
		return err
	}
	if err := a.agentVersions.check(); err != nil {
		return err
	}
	c, err := a.newClient()
	if err != nil {
		return err
	}
	data, err := c.getPages(cmd.Context(), "saved-agents/"+id+"/versions", a.agentVersions.query(), a.agentVersions.all)
	if err != nil {
		return err
	}
	out := a.output()
	return render(out, data, func(page savedAgentVersionsBody) error {
		rows := make([][]string, 0, len(page.Versions))
		for _, v := range page.Versions {
			number := "-"
			if v.Version != nil {
				number = strconv.Itoa(*v.Version)
			}
			who := v.Actor.Kind
			if v.Actor.Name != nil {
				who = *v.Actor.Name
			}
			rows = append(rows, []string{number, when(v.At), text(who), text(strings.Join(v.Changed, ", "))})
		}
		out.table([]string{"VERSION", "WHEN", "WHO", "CHANGED"}, rows)
		a.agentVersions.footer(out, len(page.Versions), page.TotalCount, page.NextCursor)
		return nil
	})
}
