package cli

import (
	"strings"

	"github.com/spf13/cobra"
)

type modelFlag struct {
	name string
}

func (m *modelFlag) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&m.name, "model", "", "run on this model of the built-in agent, one the server allows (observe doctor lists them); without it the server's default")
}

func (m modelFlag) apply(cmd *cobra.Command, payload map[string]any) error {
	if !cmd.Flags().Changed("model") {
		return nil
	}
	name := strings.TrimSpace(m.name)
	if name == "" {
		return usagef("--model must not be empty")
	}
	payload["model"] = name
	return nil
}
