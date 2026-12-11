# Query proxy

`queryproxy` runs panel queries for save validation and the proxy; `queryproxy/proxyhttp` holds the handlers (a subpackage because it reads versions through `dashboards`).

## Slots and caches

- `queryproxy.Slots` is the one gate on datasource calls: `DefaultMaxConcurrentQueries` (32, fleet-wide) divided by `fleet.Membership.Share`, then `maxUpstreamCalls` (32) per process; both runners share one `Slots`, and every `AcquireUpstream` names its datasource.
  The process limit and the fleet total of a datasource the server owns (file, built-in; `SetOwnedTotal`) are shared by every workspace, because they cap this process and the fleet; only the count and total of an app datasource (`SetTotal`) and the default limit belong to the workspace of the context.
- Divide a limit with `Share` only when it caps a total over every caller of a shared resource without backpressure; per-caller and per-process limits stay per process.
- The caches are shared by every caller in a workspace and never across workspaces (their keys carry its id), so a version that reads `${__user.*}` is cached per principal (`TestAVersionReadingTheUserIsCachedPerPrincipal`).
- The runner that validates saves stays uncached.

## Queries outside a saved Spec

The proxy accepts no query text (403 `query_not_in_spec`) except these nine, all under `DraftLimits`; no test lists the nine, so a tenth route needs its own `query_not_in_spec` case in `proxyhttp/drafts_test.go` and a line here and in the root guide.

1. `POST /datasources/{uid}/preview` (and `observations/{id}/blocks/preview`, `observation.go`): a draft panel patched into a saved version, from a signed-in user with Comment; never cached or coalesced; a bearer key gets 403 `user_session_required`.
2. `GET /observe/{id}/build/...` (`build.go`): the requester's stored build, or an Admin's read through `ViewBuild`; never cached; refuses a bearer key.
3. `POST /datasources/{uid}/query` (`explore.go`): one query, no variables, never cached; keys allowed from Viewer up.
   Its siblings `traces/{trace_id}` and `trace-stats` stay under `datasource.TraceSpanBudget` with one upstream slot.
4. `GET /observe/{id}/answer/panels/{panel_id}/data` (`answer.go`): only a query checked when the answer was saved, under the answer's access; refuses a bearer key.
5. `GET /public/{token}/...` (`public.go`): no session, latest version only, slots keyed `public:<link id>`; a free variable value is accepted only when `public.EffectiveSelections` finds it among the computed options, and a version reading `${__user.*}` answers 404.
   `GET /public/{token}` empties every `query` and drops `tags` and `links`.
   A datasource variable stays frozen on every link, so a viewer never points the queries at another datasource, and its values route lists only that frozen value (`Runner.Selected`); `public.CheckStored` checks a free link's stored datasource at create.
   An error on these routes keeps its status, code and ref with a fixed message per code (`publicFailureMessages`), never the datasource's text.
6. `POST /datasources/{uid}/trace-logs` (`tracelogs.go`): the adapter builds the query from hex-checked ids, so no query text crosses the API.
7. `GET /proposals/{id}/panels/{panel_id}/data` and `variables/{name}/values` (`proposal.go`): the proposal's stored head revision, under its dashboard's view access through `proposals.Service.PreviewDashboard`; never cached; refuses a bearer key.
8. `show_panel`'s ad hoc chart (`proxyhttp.PanelData`, no route), capped at `MaxAppDataBytes`; a saved panel uses `ResolvePanelWindow` (`TestPanelWindowMatchesTheDashboardRoute`).
9. `signals.Service.Series` (`internal/signals/series.go`, no route): the rule triggers' check each minute and the draft trigger backtest, made as the trigger's owner through `datasource.WithAccess`.
   The server builds the PromQL from a checked signal and service name, so no caller text crosses it; it is time-bounded (`ruleLookback` in `internal/studio/engine.go` for a check, the chosen window, 1 hour to 30 days, at 5-minute steps or coarser past 7 days (`backtestStepFor`) for a backtest), at most `MaxSeriesPoints` points and `topk(MaxReadServices, ...)` services, with one upstream slot.
   Rules reading the same owner, datasource and signal share one read in a tick; the backtest is a second use of the same read and never saves anything.

## Log reads

- `log-facets` (`facets.go`), `log-context` (`context.go`) and `log-patterns` (`patterns.go`) are direct datasource calls under `DraftLimits` with one upstream slot per call.
- `log-patterns` and the `log_patterns` tool share `Runner.LogPatterns`, which falls back to clustering sampled lines with `logpatterns` when no pattern source answers.
- `tailhttp` re-reads `datasource.DefaultTailLag` before its cursor and drops rows already sent, so a line is sent once and a late one still arrives.
