package cli

import (
	"errors"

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

func (a *app) workspacesMineCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "mine",
		Short: "List the workspaces the caller belongs to, with each one's address",
		Long:  "mine lists the workspaces the caller belongs to, with the address each one answers at.\nA service-account key belongs to one workspace, so with a key it lists that one; with no key it uses the person sign-in from observe login --browser.",
		Args:  noArgs,
		RunE:  a.runWorkspacesMine,
	}
}

func (a *app) mineClient() (*client, error) {
	c, err := a.newClient()
	if errors.Is(err, errUnauthorized) {
		return a.newPersonClient()
	}
	if err != nil {
		return nil, err
	}
	return c.install(), nil
}

func (a *app) runWorkspacesMine(cmd *cobra.Command, _ []string) error {
	c, err := a.mineClient()
	if err != nil {
		return err
	}
	data, err := c.get(cmd.Context(), "me/workspaces", nil)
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
