package cli

import (
	"github.com/spf13/cobra"
)

type memberWorkspace struct {
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Role  string `json:"role"`
	State string `json:"state"`
	URL   string `json:"url"`
}

type memberWorkspaces struct {
	Workspaces []memberWorkspace `json:"workspaces"`
}

func (a *app) workspacesCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "workspaces",
		Short: "List the workspaces on the server",
		Args:  groupArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(a.workspacesMineCommand())
	return cmd
}

func (a *app) workspacesMineCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "mine",
		Short: "List the workspaces the caller belongs to, with each one's address",
		Long:  "mine lists the workspaces the caller belongs to, with the address each one answers at.\nA service-account key belongs to one workspace, so with a key it lists that one.",
		Args:  noArgs,
		RunE:  a.runWorkspacesMine,
	}
}

func (a *app) runWorkspacesMine(cmd *cobra.Command, _ []string) error {
	c, err := a.newClient()
	if err != nil {
		return err
	}
	data, err := c.install().get(cmd.Context(), "me/workspaces", nil)
	if err != nil {
		return err
	}
	out := a.output()
	return render(out, data, func(mine memberWorkspaces) error {
		if len(mine.Workspaces) == 0 {
			out.notice("You belong to no workspace")
			return nil
		}
		rows := make([][]string, 0, len(mine.Workspaces))
		for _, w := range mine.Workspaces {
			rows = append(rows, []string{text(w.Slug), text(w.Name), text(w.Role), text(w.State), text(w.URL)})
		}
		out.table([]string{"SLUG", "NAME", "ROLE", "STATE", "URL"}, rows)
		return nil
	})
}
