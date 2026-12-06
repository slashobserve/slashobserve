package workspaces

import (
	"github.com/slashobserve/slashobserve/internal/lifecycle"
)

type State string

const (
	StateActive    State = "active"
	StateSuspended State = "suspended"
	StateDeleting  State = "deleting"
	StatePurged    State = "purged"
)

type Action string

const (
	ActionCreate  Action = "create"
	ActionRename  Action = "rename"
	ActionSuspend Action = "suspend"
	ActionResume  Action = "resume"
	ActionDelete  Action = "delete"
	ActionPurge   Action = "purge"
)

const (
	eventCreated   = "workspace.create"
	eventUpdated   = "workspace.update"
	eventSuspended = "workspace.suspend"
	eventResumed   = "workspace.resume"
	eventDeleted   = "workspace.delete"
	eventPurged    = "workspace.purge"
)

var Machine = lifecycle.Machine[State, Action]{
	Name:     "workspace",
	States:   []State{StateActive, StateSuspended, StateDeleting, StatePurged},
	Terminal: []State{StatePurged},
	Meaning: map[State]string{
		StateActive:    "Served: its members sign in to it, and its jobs, triggers and webhooks run.",
		StateSuspended: "Not served: requests, jobs and triggers stop, and its data is kept and still pruned.",
		StateDeleting:  "Not served; once every server has stopped serving it, the server deletes its data.",
		StatePurged:    "Its data and its secret keys are gone; its audit events stay until audit retention removes them.",
	},
	Arrive: map[State]string{
		StateActive:    eventCreated,
		StateSuspended: eventSuspended,
		StateDeleting:  eventDeleted,
		StatePurged:    eventPurged,
	},
	Moves: []lifecycle.Move[State, Action]{
		{Action: ActionCreate, To: []State{StateActive}, Who: []lifecycle.Who{lifecycle.InstallAdmin}},
		{Action: ActionRename, From: []State{StateActive, StateSuspended}, Event: eventUpdated, Who: []lifecycle.Who{lifecycle.InstallAdmin}},
		{Action: ActionSuspend, From: []State{StateActive}, To: []State{StateSuspended}, Who: []lifecycle.Who{lifecycle.InstallAdmin}},
		{Action: ActionResume, From: []State{StateSuspended}, To: []State{StateActive}, Event: eventResumed, Who: []lifecycle.Who{lifecycle.InstallAdmin}},
		{Action: ActionDelete, From: []State{StateActive, StateSuspended}, To: []State{StateDeleting}, Who: []lifecycle.Who{lifecycle.InstallAdmin}},
		{Action: ActionPurge, From: []State{StateDeleting}, To: []State{StatePurged}, Who: []lifecycle.Who{lifecycle.System}},
	},
}
