package cli

type actorText struct {
	Label     string `json:"label"`
	ActingFor *struct {
		Name string `json:"name"`
	} `json:"acting_for"`
	Agent *struct {
		Kind string `json:"kind"`
		Name string `json:"name"`
	} `json:"agent"`
}

func (a actorText) String() string {
	if a.Agent == nil || a.ActingFor == nil {
		return a.Label
	}
	switch a.Agent.Kind {
	case "builtin":
		return a.Label + " for " + a.ActingFor.Name
	case "mcp":
		return a.ActingFor.Name + " (via " + a.Agent.Name + ")"
	}
	return a.Label
}
