---
title: Webhooks
description: Send workspace activity to an outside address as signed HTTPS requests that retry in order, set up by an Admin, with what is sent, how to verify the signature and how deliveries fail and recover.
---

A webhook posts the events of the [activity log](activity.md) to an address that you choose, so another system can react to a dashboard save, a failed agent run, or a mention without polling.
Each event becomes one signed HTTPS request.
The server retries a request that fails, and a webhook never skips an event or sends a later one first.

Only an Admin can create, change, test, or delete a webhook, through Settings, the HTTP API on this page, or the [`observe webhooks`](cli.md#webhooks) commands.
A service-account key with the Admin role can do the same.
No MCP tool or agent tool reads or changes a webhook, because a webhook sends workspace activity to an outside address, and that is an Admin's decision.
Use this page to send workspace events to another system, check the signature of each request, and recover a webhook that stopped.

## Before you start

Make sure you have the following:

- The Admin role, signed in or with an Admin service-account key.
- `SLASHOBSERVE_SECRET_KEY` on the server, to seal the signing secret, as [Configuration](../reference/configuration.md#stored-secrets) describes.
  Without it, creating a webhook answers `409 secret_key_missing`.
- The receiver's domain on the [outbound allowlist](../operate/outbound-access.md).
  A webhook never adds its domain to the allowlist.
- An address that the server can reach over `https`.
  [Address rules](#address-rules) lists what the server refuses.

## Set up a webhook

1. Open Settings, and then select Webhooks.
   Only Admins see this section.
2. At the top of the section, select **Add webhook**.
   A panel opens beside the page, or at the bottom of the screen on a phone.
3. Enter the name, the https address, the message, and the events to send.
   The message is the signed JSON of [The request](#the-request) by default, or one line of text for Slack or Teams, as [Send to Slack or Teams](#send-to-slack-or-teams) describes.
   Each group of events shows how many of its events are chosen, its box chooses all of them, and its arrow lists them.
4. At the bottom of the panel, select **Add webhook**.
   If the address's domain isn't on the allowlist, the form says so and links to the Outbound access section, where an Admin can allow the domain.
5. Copy the signing secret that appears, and then select **I have copied it**.
   The page keeps the secret only until then, and the server can't show it again.

The webhook starts at the end of the log.
It sends events that happen after you created it, not older ones.
To read what came before, call `GET /api/v1/activity`.

To check the address and your signature code, select **Test** on the webhook's row.
It sends a `webhook.test` event signed like any other and reports the outcome, status, and duration.

## Watch a webhook in Settings

Each webhook in the table shows its owner, address, events, and status.
The status is one of the following:

- `Sending`.
- `Retrying`, after failed attempts.
- `Disabled`, with the reason.

A retrying webhook also says how many events wait behind the failing one and when the next attempt is due.
A webhook delivers in order, so one refused event holds back all the later ones.
The table refreshes every few seconds and when you open Attempts, so a webhook that starts failing changes its status without a reload.

The menu on a row offers these actions:

- **Edit** opens the same panel with the webhook's values.
- Enable or disable the webhook.
- **Rotate secret** and delete, each after a confirmation.
- **Make me the owner**, after a confirmation, on a webhook that someone else owns.
- **Skip stuck event** on a retrying webhook, as [Skip a stuck event](#skip-a-stuck-event) describes.

Editing a webhook or rotating its secret keeps the owner.
Over HTTP, the status is the webhook's `state`: `sending`, `retrying`, or `disabled`.
For more information, see [States](../reference/states.md).

## Choose who a webhook sends for

A webhook has an owner, which is the Admin who created it or the one who took it over on purpose.
The webhook sends an event only when its owner could read that event in the activity log at the moment of sending, by the rules in [Who sees an event](activity.md#who-sees-an-event).
So the webhook passes over an event in a folder that the owner can't view, and an event in a person's personal folder reaches only a webhook that person owns.

When the owner is deleted or stops being an Admin, the server disables the webhook with the reason `owner`.
Whoever enables it with `enabled: true` becomes its owner, because nobody else could read what it sends.
**Make me the owner**, or `PATCH` with `owner: "me"`, makes you the owner of any webhook, so from then on it sends what you can read.

## Manage webhooks over HTTP

All of these requests need the Admin role.
The following table lists them.

| Request | What it does |
| --- | --- |
| `GET /api/v1/webhooks` | Lists the webhooks, with `limit` (1 to 250), `offset` or `cursor`, and a `total_count`. |
| `POST /api/v1/webhooks` | Creates one from `name`, `url`, `event_types`, and an optional `format` and `assigned_to`, and returns it with its `secret`. |
| `PATCH /api/v1/webhooks/{id}` | Changes `name`, `url`, `format`, `event_types`, `assigned_to`, `enabled`, or `owner`. |
| `DELETE /api/v1/webhooks/{id}` | Deletes the webhook and its attempts. |
| `POST /api/v1/webhooks/{id}/secret` | Makes a new signing secret and returns it. |
| `POST /api/v1/webhooks/{id}/test` | Sends one `webhook.test` event now and returns the attempt. |
| `POST /api/v1/webhooks/{id}/skip` | Passes over the oldest event that a retrying webhook is stuck on and returns the webhook and the `skipped` attempt. |
| `GET /api/v1/webhooks/{id}/deliveries` | Lists the recent attempts, newest first, with `limit` (1 to 250), `offset` or `cursor`, and a `total_count`. |

The following example creates a webhook for failed runs:

```sh
curl -fsS -X POST -H "Authorization: Bearer $OBSERVE_TOKEN" -H "Content-Type: application/json" \
  -d '{"name":"Failed runs","url":"https://hooks.example.com/slashobserve","event_types":["run.failed"]}' \
  "$OBSERVE_SERVER/api/v1/webhooks"
```

Set `OBSERVE_SERVER` to the address of your server, and set `OBSERVE_TOKEN` to an Admin service-account key.
Replace `https://hooks.example.com/slashobserve` with your receiver's address.

The signing secret, `whsec_` followed by 43 characters, appears in this response and in the one from `/secret`, and nowhere else.
Copy it then, because the only way to get a new one is to rotate it.
Rotating takes effect at once: the next request is signed with the new secret, and the old one stops working.

The `PATCH` request does the following:

- `enabled: false` disables the webhook with the reason `manual`.
- `enabled: true` turns the webhook on again, clears the failure count, and makes it send at once.
- A new `url` keeps the webhook's place in the log, clears the failure count, and sends at once, so the webhook carries on from the event that it had reached.
- `owner: "me"` makes the caller the owner.
- `assigned_to` changes the agent the webhook is limited to, and an empty string clears it.

The `event_types` field takes the type names from [What is recorded](activity.md#what-is-recorded), at least one and each at most once.
The [admin changes](activity.md#admin-changes) are among them, and a webhook sends one only while its owner is an Admin, so an Admin can forward the audit trail to another system.

## Send one agent's runs

A webhook with `assigned_to` sends only the `run.*` events of runs that one agent took.
It takes `agent:<id>` for an agent, `grant:<id>` for a connected agent's grant and `service_account:<id>` for a service account, each with the ID that [`GET /api/v1/agents`](agents.md) lists.
The `event_types` still choose which run events go out, such as `run.failed`.
A run the Observer ran, which has no agent of its own, belongs to `agent:<the Observer's id>`.

With `assigned_to` set, the webhook sends no event that isn't a run event, even one of a chosen type, and it drops the run events of other agents.
Events it drops are not recorded as attempts, and the webhook passes over them without waiting.
A value that isn't of this form, or an ID that names no such agent, grant or service account in the workspace, answers `400 invalid_request`.
If the agent is deleted later, the webhook stays and matches nothing.
Changing `assigned_to` or `event_types` while a delivery is on its way stops that delivery pass, and the webhook carries on from where it was under the new settings.

```sh
observe webhooks add --name "CI agent failures" --url https://hooks.example.com/slashobserve \
  --event run.failed --assigned-to service_account:SERVICE_ACCOUNT_ID
```

## Send to Slack or Teams

A webhook's `format` is `generic` (the default), `slack`, or `teams`.
The signed headers go out in every format, so a receiver that you run in front of Slack can still verify them, but Slack and Teams ignore them.
The formats work as follows:

- `slack` posts `{"text": "LINE"}`, which a Slack incoming webhook address (`https://hooks.slack.com/services/...`) accepts.
- `teams` posts a `message` with one Adaptive Card that holds the line, which a Teams workflow "when a webhook request is received" address accepts.
- The line names the actor and the event type, and the title when the event has one, such as `Ada: dashboard.version_created - Checkout`.
  It never holds more than that, so an event's other data doesn't reach a chat room.

First, allow the receiver's domain in Outbound access, such as `hooks.slack.com` for Slack.
Use `format: "generic"` when your own receiver needs the whole event.

## Verify the signature of a request

Check every request before you trust it.
The signature is an HMAC-SHA256, keyed with the signing secret, of the timestamp `t`, a dot, and the raw request body.
The header carries `t` and the lowercase hex of the result as `v1`.

1. Read the raw body before you parse it.
2. Split the header at the commas and read `t` and `v1`.
3. Reject the request when `t` is more than 300 seconds from your clock, which stops someone from replaying a recorded request later.
4. Compute the HMAC over `t`, `.`, and the body, and compare it with `v1` in constant time.

To check your code, use this test vector: for the secret `whsec_test`, the timestamp `1700000000`, and the body `{"ok":true}`, the signature is `85876387ad9d6be57a04653bc0729da757049f58afb10ba6cac3bedaecf4fda3`.

A Go receiver, using only the standard library:

```go
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func verify(secret, header string, body []byte, now time.Time) bool {
	var stamp, sum string
	for _, part := range strings.Split(header, ",") {
		key, value, _ := strings.Cut(part, "=")
		switch key {
		case "t":
			stamp = value
		case "v1":
			sum = value
		}
	}
	sent, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || now.Sub(time.Unix(sent, 0)).Abs() > 5*time.Minute {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(stamp + "."))
	mac.Write(body)
	want, err := hex.DecodeString(sum)
	return err == nil && hmac.Equal(mac.Sum(nil), want)
}

func handler(secret string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil || !verify(secret, r.Header.Get("X-SlashObserve-Signature"), body, time.Now()) {
			http.Error(w, "bad signature", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
```

The same check in Python:

```python
import hashlib
import hmac
import time


def verify(secret, header, body, now=None):
    parts = dict(p.split("=", 1) for p in header.split(","))
    stamp = int(parts["t"])
    if abs((now or time.time()) - stamp) > 300:
        return False
    signed = str(stamp).encode() + b"." + body
    expected = hmac.new(secret.encode(), signed, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, parts["v1"])
```

## Skip a stuck event

A receiver that keeps refusing one event holds back every event behind it, because a webhook delivers in order.
A retrying webhook in `GET /api/v1/webhooks` carries `waiting_events`, the number of events it still has to send (counted up to 100, with `more` true beyond that), and `next_attempt_at`.

To pass over the oldest of those events:

- choose **Skip stuck event** in the webhook's menu;
- run `observe webhooks skip <id>`;
- call `POST /api/v1/webhooks/{id}/skip`.

The skipped event is never sent to this receiver.
It is recorded as a `skipped` attempt with the error `skipped_by_admin`, the failure count goes back to 0 and the webhook sends the next event at once.
The call answers `409 nothing_to_skip` when the webhook isn't retrying or is disabled, and `409 webhook_busy` while a server is delivering for it, so retry after a few seconds.

## Fix a disabled webhook

A disabled webhook sends nothing.
Its `disabled_reason` says why:

| Reason | Cause and fix |
| --- | --- |
| `manual` | An Admin disabled it. Enable it again. |
| `gone` | The receiver answered `410 Gone`. Fix the address, then enable it. |
| `failing` | 50 failed attempts in a row. Fix the receiver, then enable it. |
| `owner` | The owner was deleted or stopped being an Admin. Enable it as the new owner. |
| `secret_unreadable` | `SLASHOBSERVE_SECRET_KEY` changed. Rotate the secret first, then enable it. |

Enable it with `PATCH` and `enabled: true`; it continues from the event it stopped at.
Events that happened while it was disabled are still in the log, so after a long outage read `GET /api/v1/activity` with `since` to see what you may have missed.

## Reference

### Address rules

The address must be `https` on port 443 with a domain name, with no user name, password or fragment, and at most 2048 bytes.
An address that breaks one of these rules answers `400 invalid_request` with a message that names the rule, such as `url must use port 443, got 8443` or `url host: an IP address is not allowed; use a domain name`.

Details of the rules:

- A receiver on `localhost`, a private IP address or another port is refused on purpose, because the server only calls public addresses.
  To test against a service on your own machine, publish it behind an https domain with a tunnel or a reverse proxy.
- The request goes through the same [outbound access](../operate/outbound-access.md) rules as every other call the server makes: a public address only, and the domain must be on the allowlist.
- If the domain isn't allowed, creating the webhook answers `403 outbound_domain_not_allowed`, and an Admin has to allow the domain first.
- If an Admin removes the domain later, the attempts fail with `domain_not_allowed` and the webhook retries until the domain is back.

### Limits

| Limit | Value |
| --- | --- |
| Webhooks on the server | 20; the 21st answers `422 too_many_webhooks` |
| Address length | 2048 bytes |
| Request body | 64 KiB |
| Time the receiver has to answer | 10 seconds |
| Age at which an event expires | 24 hours |
| Failed attempts in a row before the webhook is disabled | 50 |
| Time an attempt is kept | 7 days |

An event whose body would pass 64 KiB is never sent.
It is recorded as a `skipped` attempt with the error `too_large`, and the webhook moves on to the next event.

Changing `SLASHOBSERVE_SECRET_KEY` makes every stored secret unreadable: each webhook is disabled with the reason `secret_unreadable`.

### The request

Each request is a `POST` with a JSON body and three headers:

| Header | Value |
| --- | --- |
| `X-SlashObserve-Event` | The event type, such as `dashboard.version_created`, or `webhook.test`. |
| `X-SlashObserve-Delivery` | The delivery id, the same for every attempt at one event. |
| `X-SlashObserve-Signature` | `t=<unix seconds>,v1=<hex>`, described in [Verify the signature of a request](#verify-the-signature-of-a-request). |

The body has the delivery id, the webhook id, the type and the event as the activity API returns it:

```json
{
  "delivery_id": "6c1f0f1e-6a53-4c8e-9c63-2f4d5f0b8a11.412",
  "webhook_id": "6c1f0f1e-6a53-4c8e-9c63-2f4d5f0b8a11",
  "type": "dashboard.version_created",
  "event": {
    "seq": 412,
    "type": "dashboard.version_created",
    "target": {"kind": "dashboard", "id": "3d2e9a5c-1b0f-4c7a-8d41-0e6f2b9a7c10"},
    "dashboard_id": "3d2e9a5c-1b0f-4c7a-8d41-0e6f2b9a7c10",
    "folder_id": "b7a4d0e2-5c19-4f6a-9d3e-8a21c4f7e605",
    "actor": {"kind": "user", "id": "9f1c2d3e-4a5b-4c6d-8e7f-0a1b2c3d4e5f", "name": "Ada", "origin": null, "client": null, "run_id": null, "label": "Ada"},
    "data": {"version": 12, "parent_version": 11, "title": "Checkout", "summary": "Add a latency panel"},
    "created_at": "2026-11-11T09:30:00Z"
  }
}
```

`event` follows the rules of [What data holds](activity.md#what-data-holds): ids, numbers, titles and enums, never a prompt, a comment or a query.
A `webhook.test` body has `"event": null`.
Treat unknown fields as allowed, because a later version may add some: the `run.succeeded` event of a health repair that saved a version carries `dashboard_title` and `panels_repaired` in `data` beside the fields every run event has.

### Delivery rules

- **At least once.**
  A request can reach you twice, for example when your answer was lost on the way back.
  Enabling a webhook or changing its address while a request is on its way drops that attempt: it isn't recorded, and the event is sent again at once to the address the webhook then has.
  Keep the delivery ids you handled and ignore a repeat.
- **In order for one webhook.**
  A webhook sends its next event only after the previous one was delivered, so a failing event holds back the events behind it.
  Different webhooks don't wait for each other.
- **`seq` isn't the order.**
  Events are ordered by their position in the log, which isn't always the order of `seq`; see [Order and resuming](activity.md#order-and-resuming).
  Rely on the order requests arrive in, not on `seq` growing.
- **A `2xx` answer delivers the event.**
  Any other answer, a timeout, a refused connection or a blocked address is a failed attempt.
  The server doesn't follow a redirect, so a `3xx` is a failed attempt.
- **Retries back off.**
  The wait before attempt `n + 1` is `min(5 seconds * 2^(n-1), 15 minutes)`, so 5 seconds, 10, 20, and 15 minutes from the ninth failure on.
  When the receiver answers `429` or `503` with a `Retry-After` header, the server waits that long instead, at least 5 seconds and at most 1 hour.
- **An event expires after 24 hours.**
  An event that is more than 24 hours old when its turn comes is passed over, so a webhook that was down for days doesn't replay all of it and one bad event can't hold the webhook forever.
  Each one is recorded as a `skipped` attempt with the error `expired`, so the attempts list shows what the receiver never got.
- **Some answers stop the webhook.**
  A `410 Gone` disables it with the reason `gone`, and 50 failed attempts in a row disable it with `failing`.

### Attempts

Each attempt is kept for 7 days.
Read them with `GET /api/v1/webhooks/{id}/deliveries`, `observe webhooks deliveries` or Attempts in Settings.
Attempts shows 50 at a time, and the pager under the list sets 50, 100 or 250.

| Field | Holds |
| --- | --- |
| Time and duration | When the attempt ran and how long it took. |
| Status | The receiver's HTTP status. |
| Outcome | `delivered`, `failed` or `skipped`. |
| Error code | One of the codes below, when there is one. |

The error codes are `status`, `unreachable`, `blocked_address`, `domain_not_allowed`, `too_large`, `skipped_by_admin` and `expired`.
The server never stores or logs the address's path, a header, the request body or what the receiver answered, only that status and code.

## See also

- [Activity](activity.md) is the log whose events a webhook sends.
- [Outbound access](../operate/outbound-access.md) allows the receiver's domain.
- [CLI](cli.md#webhooks) lists the `observe webhooks` commands.
- [Configuration](../reference/configuration.md#stored-secrets) describes the key that seals the signing secret.
