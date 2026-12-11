package cli

import (
	"net/http"

	"github.com/spf13/cobra"
)

type answerEnvelope struct {
	Finding findingSummary `json:"finding"`
}

func (a *app) answerCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "answer <request-id>",
		Short: "Print the answer a request gave",
		Long:  "answer prints the answer of a request that ended in an answer: its title, text, causes of an investigation and where it is saved.\nOnly someone who may read the request, or the observation it was saved into, can read it; anyone else gets not found.\nThe answer's id is the request's id.",
		Args:  rangeArgs(0, 1, "at most one request id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			data, err := a.fetch(cmd.Context(), "observe/"+id+"/answer", nil)
			if err != nil {
				return err
			}
			out := a.output()
			return render(out, data, func(e answerEnvelope) error {
				printFinding(out, e.Finding, id)
				return nil
			})
		},
	}
	cmd.AddCommand(a.answerDashboardCommand())
	return cmd
}

func (a *app) answerDashboardCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "dashboard <request-id>",
		Short: "Save an answer's evidence panels as a new dashboard",
		Long:  "dashboard saves the evidence panels of the answer a request gave as a new dashboard in your My Dashboards, running every evidence query again first.\nAn answer with no evidence panels is refused with finding_has_no_evidence.",
		Args:  exactArgs(1, "one request id"),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseID(args[0])
			if err != nil {
				return err
			}
			return a.observationCall(cmd, http.MethodPost, "observe/"+id+"/answer/dashboard", nil, func(out *output, data []byte) error {
				made, err := decode[dashboardWithVersion](data)
				if err != nil {
					return err
				}
				out.confirm("Saved as dashboard %s", text(made.Dashboard.ID))
				return nil
			})
		},
	}
}
