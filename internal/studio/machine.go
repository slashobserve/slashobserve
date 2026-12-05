package studio

import (
	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
)

type State string

const (
	StateActive            State = "active"
	StatePaused            State = "paused"
	StateStoppedLostAccess State = "stopped_lost_access"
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
)

const (
	auditCreate audit.Action = "saved_agent.create"
	auditUpdate audit.Action = "saved_agent.update"
	auditPause  audit.Action = "saved_agent.pause"
	auditResume audit.Action = "saved_agent.resume"
	auditRun    audit.Action = "saved_agent.run"
	auditStop   audit.Action = "saved_agent.stop"
	auditDelete audit.Action = "saved_agent.delete"
)

var ownerOrAdmin = []lifecycle.Who{lifecycle.Requester, lifecycle.Admin}

var Machine = lifecycle.Machine[State, Action]{
	Name:   "saved_agent",
	States: []State{StateActive, StatePaused, StateStoppedLostAccess},
	Meaning: map[State]string{
		StateActive:            "Saved and ready: Run now starts a run as its owner.",
		StatePaused:            "Switched off by its owner or an Admin; nothing runs it until it is resumed.",
		StateStoppedLostAccess: "Stopped by the server because its owner can no longer read a datasource or folder in its scope; resume it once the access is back or change its scope.",
	},
	Arrive: map[State]string{
		StateActive:            string(auditCreate),
		StatePaused:            string(auditPause),
		StateStoppedLostAccess: string(auditStop),
	},
	Moves: []lifecycle.Move[State, Action]{
		{Action: ActionCreate, To: []State{StateActive}, Who: []lifecycle.Who{lifecycle.Editor}},
		{Action: ActionUpdate, From: []State{StateActive, StatePaused, StateStoppedLostAccess}, Event: string(auditUpdate), Who: ownerOrAdmin},
		{Action: ActionPause, From: []State{StateActive}, To: []State{StatePaused}, Who: ownerOrAdmin},
		{Action: ActionResume, From: []State{StatePaused, StateStoppedLostAccess}, To: []State{StateActive}, Event: string(auditResume), Who: ownerOrAdmin},
		{Action: ActionRun, From: []State{StateActive}, Event: string(auditRun), Who: ownerOrAdmin},
		{Action: ActionStop, From: []State{StateActive, StatePaused}, To: []State{StateStoppedLostAccess}, Who: []lifecycle.Who{lifecycle.System}},
		{Action: ActionDelete, From: []State{StateActive, StatePaused, StateStoppedLostAccess}, Event: string(auditDelete), Who: ownerOrAdmin},
	},
}
