---
title: Agent Studio
description: Save an agent that watches part of your data, give it instructions, a scope, a tool list and a cost cap, run it by hand, and read what it found in its own observation.
---

A saved agent is a standing set of instructions for the Observe Agent.
You write what to watch and what is worth reporting, choose what it may read and which tools it may call, and run it when you want.
Nothing wakes it by itself yet: every run starts when someone presses **Run now**.

Each saved agent has one observation, made when you save it and named after the agent.
Its findings land there, and it follows the rules of every [observation](observations.md).

## What a saved agent holds

- **Name**: unique ignoring case, at most 120 characters.
  Renaming the agent renames its observation.
- **Owner**: the person or the service-account key that saved it.
  A run starts as the owner, so it reads only what the owner can read.
- **Instructions**: what to watch and what is worth reporting.
  They are the prompt of every run.
- **Scope**: the datasources and folders a run may read.
  Empty means everything the owner can read.
  A scope can only hold what the owner can read, and a run narrows every read to it; the agent's own observation stays writable so findings land.
- **Tools**: the tools a run may call, besides `save_finding`, `note_hypotheses` and `list_more_tools`.
  Only investigation tools the owner may call can be listed, and the MCP source tools need a source open to the owner.
  A run that calls a tool outside the list is refused with a plain reason and carries on.
- **Tell**: the people and teams the findings are for.
  They are stored and shown; nothing is sent to them yet.
  Each must exist when you add it.
  Someone who is deactivated later stays on the list as unavailable until you take them off.
- **Model and effort**: checked against the models the server allows, like the model of any run.
  Left empty, a run uses the server's default.
  The model must have a price, or the agent cannot be saved or run, because its budget could not be enforced.
- **Budget per run**: the most one run may cost, 1 US dollar by default.
  The server's own limit per run still applies, and the lower of the two ends the run.
- **Activation**: `manual`, the only kind for now.

## States

| State | Meaning |
|---|---|
| `active` | Ready: Run now starts a run. |
| `paused` | Switched off by the owner or an Admin. Run now is refused until it is resumed. |
| `stopped_lost_access` | Stopped because the owner can no longer read a datasource or folder in the scope. |

The server checks the scope when a run is queued and again when a worker claims it.
If the owner lost access in between, the agent moves to `stopped_lost_access` and the run ends as failed with the reason `saved_agent_refused`.
Resume a stopped agent once the access is back, or change its scope; resuming checks the scope again.
The [states reference](../reference/states.md) lists every move.

## Who may do what

Anyone with the Editor role can save an agent.
The owner and Admins can change, pause, resume, run and delete it.
Admins can run another person's agent, and the run still starts as its owner.
Anyone who can view the agent's observation can read the agent; only the owner and Admins see its last runs.

## Run now

Run now starts an ordinary investigation as the owner, with the agent's instructions, datasource scope, model and effort.
Its tool list, folder scope and cost cap hold for that run only; editing the agent later changes none of the runs already waiting.
The run record names the saved agent it ran for, and the finding lands in the agent's observation.
If the agent's observation was deleted, Run now makes a new one with the same name.
Deleting an agent keeps its observation and findings.

## Use it from the API, MCP and the CLI

The API is `/api/v1/saved-agents`: list, create, read, change, pause, resume, run and delete, with `GET /api/v1/saved-agent-tools` listing the tools an owner may allow, and `?agent_id=` giving the list of that agent's owner when an Admin edits someone else's agent.
The MCP tools are `list_saved_agents`, `get_saved_agent`, `create_saved_agent`, `update_saved_agent`, `pause_saved_agent`, `resume_saved_agent` and `run_saved_agent`.
No MCP tool deletes, and an agent inside a run cannot call any of them.
The CLI has `observe agents list`, `get`, `create`, `update`, `pause`, `resume`, `run` and `delete`.
Every create, change, pause, resume, stop, run and delete is written to the [audit trail](../reference/audit-queries.md).

## In the web app

**Agent Studio** is the page that was called Agents, and it has four tabs: **Saved agents**, **Observe Agent**, **Connected agents** and **Service accounts**.
**Saved agents** lists every agent you can see with its owner, state and budget per run, and a **Run now** button where you may run it.
An Editor or an Admin sees **New agent**, which opens the form to name the agent, write its instructions, pick datasources, folders and tools, choose who to tell, set a model, an effort and a budget per run, and save it.
An agent's page shows the same fields, its last runs, and a link to the observation its findings land in.
**Edit**, **Pause**, **Resume**, **Run now** and **Delete** appear only where the server allows them for you.
