---
title: A2A
description: Let another agent, such as an incident bot or another team's orchestrator, hand a task to Observer over the A2A protocol, with the agent card, who may call, how a task maps to a chat and a run, and what comes back.
---

Another agent can hand a task to Observer over [A2A](https://a2a-protocol.org), the Agent2Agent protocol.
Each task is an ordinary run of whoever called, so it has the same access, budgets and daily caps as a question asked in the web app.
Use this page to point an outside agent at Observer and read what it gets back.

To hand a run from this workspace to an outside agent instead, see [Add an A2A agent](studio.md#add-an-a2a-agent).

## Before you start

Make sure you have the following:

- The built-in agent on, with a model on the server.
  With the built-in agent off, the agent card and every A2A endpoint answer `404 agent_off`.
- A caller that Observer trusts: a service-account key whose account takes A2A tasks, or a person who signs the client in through OAuth.
  [Let an account hand tasks over A2A](../operate/service-account-keys.md#let-an-account-hand-tasks-over-a2a) explains the switch.

## Find the agent card

The agent card is at `<public url>/.well-known/agent-card.json`, or `<public url>/w/<slug>/.well-known/agent-card.json` on a server with more than one workspace.
Anyone can read it.

The card lists two endpoints:

| Binding | Address |
| --- | --- |
| `JSONRPC` | `/a2a` |
| `HTTP+JSON` | `/a2a/v1` |

It also lists streaming, push notifications, the skills Ask, Investigate and Build a dashboard, and two ways to sign in: an HTTP bearer service-account key and the server's OAuth issuer, the same one that MCP clients use.
Every call sends the header `A2A-Version: 1.0`.

## Hand over a task

Send a message with `SendMessage` or `SendStreamingMessage`.
Its text parts are the question.

A data part with the metadata `schema: task.v1` chooses what Observer does:

| Field | What it holds |
| --- | --- |
| `skill` | `ask` (the default), `investigate` or `build-dashboard`. |
| `dashboard_id` | A dashboard to ask about or investigate. |
| `observation_id` | An observation to investigate. |

`build-dashboard` builds a new dashboard and takes no `dashboard_id` or `observation_id`.

Observer maps a message this way:

- A message without a `contextId` opens a new private chat of the caller, and its first top-level message starts a thread.
  The task's `contextId` is that thread's id.
- A message with a `contextId` asks again in that thread, as a follow-up.
- A message with a `taskId` asks again in that task's thread and starts a new task there.
- A task is the run that the message started, and its id is the run's id.

A send waits until the task ends, unless its `configuration` sets `returnImmediately` to `true`.

## Follow a task

| Method | What it does |
| --- | --- |
| `GetTask` | Reads one task. |
| `ListTasks` | Lists the caller's tasks, newest first, by `contextId`, state and time. |
| `CancelTask` | Cancels a task that has not ended. A running task comes back as working while it is canceling, and ends as canceled once it stops. |
| `SubscribeToTask` | Streams a running task's updates. |

A caller sees and cancels only its own tasks.
A task that someone else started, or a run that started anywhere but A2A, answers as not found.
A caller can hold 10 streams open at once, and a stream ends when its service account stops taking A2A tasks.

`GetExtendedAgentCard` answers as unsupported.

## Get a push notification when a task ends

Observer can post a task to the caller's address when the task ends, so the caller doesn't have to poll or keep a stream open.
Give the address in the message's `configuration.taskPushNotificationConfig`, or set it later with `CreateTaskPushNotificationConfig`.

A push config works as follows:

- A task keeps one push config, and setting another replaces it.
  Its `id` is `default` when you give none.
- The address must be `https` with no user name or password in it.
- `GetTaskPushNotificationConfig`, `ListTaskPushNotificationConfigs` and `DeleteTaskPushNotificationConfig` read and remove it.
- Observer keeps the config sealed with the workspace's secret key.

When the task ends, Observer posts it once as `{"task": ...}`, holding what a [finished task](#what-a-finished-task-holds) holds.
The post carries these headers:

- `Authorization: <scheme> <credentials>`, when the config has `authentication`.
- `X-A2A-Notification-Token`, when the config has a `token`, so the receiver can check that the post is for its task.

The `a2a_push` job sends the posts every minute, so a post can come up to a minute after the task ends.
It follows the same rules as a [webhook](../operate/outbound-access.md#a2a-push-notifications), so the address's domain must be on the workspace's allowlist.
Delivery works as follows:

- A `2xx` answer delivers the post.
- A `4xx` answer other than `408` and `429`, a domain that isn't allowed and an address that isn't public drop the post.
- Any other failure is tried again every minute, until an hour after the task ended.
- The stored push config is cleared once it is delivered or dropped, and in any case two hours after the task ended.
- Only the end of a task is pushed, so stream the task with `SubscribeToTask` to see each update.

## What a finished task holds

A finished task carries the run's result as artifacts:

- A text part with the answer, and a data part with the metadata `schema: answer.v1` holding the answer as JSON.
- Links to the chat, the dashboard that the run built or changed, and the observation that holds a saved finding.

A failed task carries the run's error in its status message.

## Errors

| Answer | Why |
| --- | --- |
| `401 unauthenticated` | The request has no valid key or OAuth token. |
| `403 a2a_not_allowed` | The key's service account doesn't take A2A tasks. |
| `404 agent_off` | The built-in agent is off on this server or workspace. |
| Invalid params | The message is not one Observer can start, such as an unknown `skill` or a `contextId` that isn't a thread of the caller. |
| Unauthorized | The caller may not start the run, such as a Viewer asking for a dashboard. |
| Unsupported operation | Observer can't take the task now: no model is configured, or the caller has too many runs queued. |

## Audit

Each task that starts records `a2a.task_start`, with the skill and the `contextId`, and each cancel records `a2a.task_cancel`.
Setting or deleting a push config records `a2a.push_config`, with the address's host and whether it was deleted.
See [Audit queries](../reference/audit-queries.md).

## See also

- [Agents](agents.md)
- [Agent Studio](studio.md)
- [Service-account keys](../operate/service-account-keys.md)
