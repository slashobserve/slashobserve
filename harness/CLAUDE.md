# harness

The harness (`slashobserve-harness`) is the built-in agent as an ordinary claimer: it runs the model loop and works a run through the claim tools over MCP.
The server keeps only the run's lifecycle; routing, the preflight sweep, the run text, the guards, grounding and the conclude rule live here.
Session rules (retry in one place, append-only provider history, reasoning parts kept) are in the root `CLAUDE.md` under Dependencies.

## Layout

- `src/protocol.ts`: the claim tools and `_meta` keys as zod schemas.
- `src/env.ts`: the harness's whole configuration is the server address, token, slots and log level; it has no provider, model or key of its own.
  Every claim carries `model` (`provider`, `model`, `effort`, `api_key`, `base_url`), which the server resolved from the run's workspace, so each pass builds its session from it (`session/factory.ts`), `usage` reports the provider, model and effort that ran, a refused key is `provider_auth`, and a provider's error text has the key redacted (`redactedKey`).
- `src/run.ts`: one run's loop (brief, `RunState.start`, task type reported before the tools are listed, one model session per pass); a guard stop fails the run with the guard's code, and when the offer sets `max_model_calls` (0 is no limit), an attempt that has made that many model calls, failed ones included, fails with `model_call_limit` before the next.
- `src/runstate.ts`: the agent's own state for a run, kept in `agent_state`, so a resumed attempt neither routes nor sweeps again.
- `src/turn.ts`: one model turn: reads in parallel (at most 4), then saves one at a time, each through a `Watch`; a refused call never reaches the server.
- `src/phase.ts`: the one list of save, query and data-reading tools (`readsData`); `read_series` is for the sweep only and never offered to the model.
  `react` and `unreact` (`isReaction`) are writes on the server that the guard admits beside reads in flight and outside the write cap, and that `made.ts` and `offersWrite` leave out; the server keeps their limit.
- `src/draft.ts`: model calls for the server's query drafts (`claim_draft`, `finish_draft`); the server writes the request and checks every answer, so no draft text or rule lives here.
- `src/modellist.ts`: lists a provider's models for the server (`claim_model_list`, `finish_model_list`): only `GET /v1/models` (Anthropic paginated with `display_name`, OpenAI and compatible addresses ids only), never a generation.
  The key lives only in that request's variables, no redirect is followed, and nothing of the request is logged but its id and provider.
- `src/shutdown.ts` and `main.ts`: keep `process.on` for `SIGTERM` and `SIGINT`, because a second signal on a one-shot listener kills the process before it releases its runs.
- `src/guard/`: the run guards; one call key for every call (`callKey`, canonical JSON), each finding send-back once per attempt, never re-armed by a restart; Go step texts are kept; scenarios in `test/fixtures/guard/`.
  `report_run`'s `conclude: true` calls `Guard.concludeNow` once: every later read is refused (`conclude_now`), the stage is `conclude`, and the model is told once to save its finding.
  A grown call limit records a `stage` step with `budget`, its text built from numbers only (`growthStep`), and reading on at the ceiling without a finding fails `call_ceiling`.
  A stored `agent_state` with `continued` (a continued or resumed investigation) calls `Guard.continueWith` once: it clears the stall and conclude state and, with `extra_calls`, sets the limit to the calls made plus those, raising the ceiling if needed, and records a `stage` step with `budget`.
- `src/session/`: one model session per provider; `replay/` plays `e2e/fixtures/llm/`, whose format `e2e/CLAUDE.md` describes.
  A compaction (a call timeout, a cut-off, a nudge, or a save that takes a build session past `session_renew_bytes`) starts the history again from a fresh brief and keeps the last turns with their tool results cut (`compactTail*`, `compactResultBytes` in `run.ts`); `Pruner` stubs only read results, never a save's or an error's.
  `forCall` (`mechanics/tuning.ts`) raises the effort one step on the first call of a session before any build save, and halves `max_tokens` on later calls, never below `minBuildMaxTokens` or above the configured limit, sending a cut-off call once more at the configured limit (`cutOffEarly`).
  A failed attempt still costs: its usage is the tokens the provider reported in raw chunks (`usageOf`), else an input estimate (`estimateTokens`) once the response started; a retried turn sums it into `turn.usage`, a failed call carries it as `CallError.spent`, and `run.ts` adds both to the run's totals.
- `src/route/`: the task classifier, its word lists only in `spec/route/words.json`, which the web composer reads to infer a run kind; the server narrows the tools, and its task types and playbooks are checked against `spec/examples/agent/route/task-tools.json`, which the Go registry test keeps current.
- `src/prompts/` and `src/brief/`: the run system text (imported from `internal/agent/prompts/`) and the brief.
  The run system text lives in the text files of `internal/agent/prompts/`; an edit to one updates the harness goldens in the same commit (`UPDATE_GOLDENS=1 bun test test/prompts.test.ts`, and `test/brief.test.ts` for the brief).
  A brief with `run_input` (`run_input.v1`, one renderer per layer in `src/brief/runinput.ts`) takes its prompt, references, anchor, continue note and thread text from it; the system text gains only a fixed sentence per agent kind, and the agent's name, instructions (in `<agent_instructions>`) and scope go in the context as quoted data; every layer's text goes through `escapeTags`, so none can close `<request>` or `<agent_instructions>`; a brief without one renders as before.
  The brief names the request's `context` references by kind, name and id (never a name read from the prompt); the server already folded their datasources, services and window into `datasource_uids`, `services` and `from`/`to`, so the harness narrows nothing itself.
- `src/grounding/`: finding grounding (`off`, `enforce`); `call_mcp_tool` text is recorded as names only.
- `src/code/`: Code Mode (`SLASHOBSERVE_AGENT_CODE_MODE`, `code_mode` in the offer's `agent`), in investigations and chat questions only (`codeModeIn`): `run_code` runs a TypeScript program in QuickJS (`sandbox.ts`, the WebAssembly imported as a file so the binary embeds it) over the reads of `callableFromCode`, each call through the turn's `Watch` and counted by `Guard.countCodeCall`; saves, writes and `call_mcp_tool` are never callable from code.
  `run_code` is the one tool not defined in `internal/agent/tools`: a harness-only wrapper with no server tool behind it, so its text lives in `src/code/mode.ts` and the server's tool counts and surface tests do not include it.
- `src/triage/`: the preflight sweep (`defaultLimits`) over `sourcesOf(brief.datasources)` (`everyone` datasources only, never `slashobserve-audit`); its reads carry `_meta["slashobserve.com/call"].sweep`, so they record no step and count nothing on the server, and `conclude.ts` holds the conclude rule.

## Rules

- ESLint rejects `as` and `!` in `src`; check outside values with zod or `src/narrow.ts`, and each `eslint-disable` line states its constraint.
- Never log settings, keys, prompts, tool inputs, tool results or model text; `log()` takes only scalar `Fields`.
- A claim-protocol change starts in Go and `docs/use/mcp.md`, and the zod schemas follow.
- Nothing the harness needs may become a requirement for other claimers.

From `harness/`: `bun install --frozen-lockfile`, `bun run typecheck`, `bun run lint`, `bun run format:check`, `bun test`; `make harness` builds `bin/slashobserve-harness`.
