package studio

import (
	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
)

type State string

const (
	StateActive            State = "active"
	StatePaused            State = "paused"
	StatePausedBudget      State = "paused_budget"
	StatePausedAdmin       State = "paused_admin"
	StateStoppedLostAccess State = "stopped_lost_access"
	StateUnreachable       State = "unreachable"
)

type Action string

const (
	ActionCreate Action = "create"
	ActionUpdate Action = "update"
	ActionPause  Action = "pause"
	ActionResume Action = "resume"
	ActionRun    Action = "run"
	ActionStop   Action = "stop"
	ActionDelete Action = "delete"

	ActionPauseAll     Action = "pause_all"
	ActionResumeAll    Action = "resume_all"
	ActionBudgetPause  Action = "budget_pause"
	ActionBudgetResume Action = "budget_resume"
	ActionUnreachable  Action = "unreachable"
	ActionReachable    Action = "reachable"
)

const (
	auditCreate audit.Action = "saved_agent.create"
	auditUpdate audit.Action = "saved_agent.update"
	auditPause  audit.Action = "saved_agent.pause"
	auditResume audit.Action = "saved_agent.resume"
	auditRun    audit.Action = "saved_agent.run"
	auditStop   audit.Action = "saved_agent.stop"
	auditDelete audit.Action = "saved_agent.delete"

	auditPauseBudget  audit.Action = "saved_agent.pause_budget"
	auditResumeBudget audit.Action = "saved_agent.resume_budget"
	auditPauseAll     audit.Action = "saved_agent.pause_all"
	auditResumeAll    audit.Action = "saved_agent.resume_all"
	auditUnreachable  audit.Action = "saved_agent.unreachable"
	auditReachable    audit.Action = "saved_agent.reachable"
)

var (
	ownerOrAdmin = []lifecycle.Who{lifecycle.Requester, lifecycle.Admin}
	allStates    = []State{StateActive, StatePaused, StatePausedBudget, StatePausedAdmin, StateStoppedLostAccess, StateUnreachable}
)

var Machine = lifecycle.Machine[State, Action]{
	Name:   "saved_agent",
	States: allStates,
	Meaning: map[State]string{
		StateActive:            "Saved and ready: Run now starts a run as its owner.",
		StatePaused:            "Switched off by its owner or an Admin; nothing runs it until it is resumed.",
		StatePausedBudget:      "Reached its monthly budget; it runs again when the month turns or someone raises the budget.",
		StatePausedAdmin:       "Paused with every saved agent by an Admin; only a person's Run now starts it until an Admin resumes them all.",
		StateStoppedLostAccess: "Stopped by the server because its owner can no longer read a datasource or folder in its scope; resume it once the access is back or change its scope.",
		StateUnreachable:       "An A2A agent whose card or endpoint stopped answering; the server makes it active again when it answers, and an Admin may resume it to try again.",
	},
	Arrive: map[State]string{
		StateActive:            string(auditCreate),
		StatePaused:            string(auditPause),
		StatePausedBudget:      string(auditPauseBudget),
		StatePausedAdmin:       string(auditPauseAll),
		StateStoppedLostAccess: string(auditStop),
		StateUnreachable:       string(auditUnreachable),
	},
	Moves: []lifecycle.Move[State, Action]{
		{Action: ActionCreate, To: []State{StateActive}, Who: []lifecycle.Who{lifecycle.Editor}},
		{Action: ActionUpdate, From: allStates, Event: string(auditUpdate), Who: ownerOrAdmin},
		{Action: ActionPause, From: []State{StateActive, StateUnreachable}, To: []State{StatePaused}, Who: ownerOrAdmin},
		{Action: ActionResume, From: []State{StatePaused, StateStoppedLostAccess, StateUnreachable}, To: []State{StateActive}, Event: string(auditResume), Who: ownerOrAdmin},
		{Action: ActionRun, From: []State{StateActive, StatePausedAdmin}, Event: string(auditRun), Who: ownerOrAdmin},
		{Action: ActionStop, From: []State{StateActive, StatePaused, StatePausedBudget, StatePausedAdmin, StateUnreachable}, To: []State{StateStoppedLostAccess}, Who: []lifecycle.Who{lifecycle.System}},
		{Action: ActionPauseAll, From: []State{StateActive, StatePausedBudget, StateUnreachable}, To: []State{StatePausedAdmin}, Who: []lifecycle.Who{lifecycle.Admin}},
		{Action: ActionResumeAll, From: []State{StatePausedAdmin}, To: []State{StateActive}, Event: string(auditResumeAll), Who: []lifecycle.Who{lifecycle.Admin}},
		{Action: ActionBudgetPause, From: []State{StateActive}, To: []State{StatePausedBudget}, Who: []lifecycle.Who{lifecycle.System}},
		{Action: ActionBudgetResume, From: []State{StatePausedBudget}, To: []State{StateActive}, Event: string(auditResumeBudget), Who: []lifecycle.Who{lifecycle.System}},
		{Action: ActionUnreachable, From: []State{StateActive}, To: []State{StateUnreachable}, Who: []lifecycle.Who{lifecycle.System}},
		{Action: ActionReachable, From: []State{StateUnreachable}, To: []State{StateActive}, Event: string(auditReachable), Who: []lifecycle.Who{lifecycle.System}},
		{Action: ActionDelete, From: allStates, Event: string(auditDelete), Who: ownerOrAdmin},
	},
}
