package tools

import (
	"slices"

	"github.com/slashobserve/slashobserve/internal/agent/route"
)

func TaskTools(task route.Task) []string {
	if task == route.Full {
		return nil
	}
	return slices.Concat(taskBasics, taskTools[task])
}
