# End-to-end tests

Rules for `scripts/e2e.sh` (curl checks against the compose stack) and Playwright in `web/e2e`.
A change adds no new check unless the owner asks for one.
`docs/contributing/testing.md` describes the stack, its ports, waits and the warm start.

## Playwright

- Specs hold only critical journeys through the real stack; a rendering, focus or state detail belongs in a web unit test.
- Import `test` and `expect` from `web/e2e/fixtures.ts`, which fails a test whose page logs a console error.
- The `setup` project signs in once and saves `web/e2e/.auth/user.json`; a spec that must be signed out sets an empty `storageState` (`public-link.spec.ts`).
- Never revoke the shared e2e user's sessions (`DELETE /api/v1/users/{id}/sessions`), because every spec after it is signed out.

## The stack

- The `slashobserve-e2e` project never touches a developer's `make demo` stack, and its shop state lives in `deploy/astronomy/.state/<project>`, so parallel stacks never share a flag file or key.
- `scripts/e2e.sh` holds a `flock` on `/tmp/<project>-run.lock` for a whole run; the path is fixed because `TMPDIR` differs between shells and agents, so never remove or rename it during a run.
- Every `docker compose exec` uses `-T` with stdin from `/dev/null`, because an inherited stdin once hung a run.
- Checks on telemetry that may still be arriving poll with a bound instead of asserting once.
- A check that reads four minutes of Prometheus history waits for that history first and runs near the end of `run`.
- A check that sets `paymentFailure` resets it, so never run the API and browser suites at the same time against one stack.
  Fault checks read only the last two minutes of data, so an earlier run's errors cannot satisfy them.

## Replay model

- E2E never calls a live model: it runs `SLASHOBSERVE_LLM_PROVIDER=replay`, and the harness plays the fixtures in `e2e/fixtures/llm/` (`harness/src/session/replay/`, which reports a bad fixture by file and value path).
- A fixture is one JSON file per prompt with `prompt` and `turns`; a tool error not declared in `expect` fails the run, and a prompt or comment with no fixture fails its revision.
- A turn may carry `"fault": {"kind": "...", "delay_ms": N}` instead of `text` or `tool_calls`: `rate_limited`, `server_error` and `call_timeout` fail one call (429, 500, none) and the turn answers on the next; `max_tokens` and `refusal` end the turn with that stop reason; `delay` waits, then answers.
- A session restarted mid-build resumes at `resumes."<k>"` (k saves), and a missing segment fails the revision.
  `"resume_after_saves": true` instead resumes after the k-th turn holding a `create_dashboard`, `update_dashboard` or `update_panels` call, assuming every save accepted; it is refused with `resumes`, with two saves in one turn, or with `expect` on the turn after a save.
- Replay counts `output_tokens` as tool call input bytes divided by 3.2; a turn over `SLASHOBSERVE_LLM_MAX_TOKENS` ends as `max_tokens` without running its calls, so keep a turn's tool input well under it (16,000 tokens is about 51 KB).

## Shop data

- Checks and fixtures select span metrics `traces_span_metrics_calls_total` and `traces_span_metrics_duration_milliseconds_bucket` (labels `service_name`, `span_name`, `span_kind`, `status_code`, `job`), service metrics such as `http_server_request_duration_seconds_bucket`, container metrics by `container_name`, host `system_*` metrics, ClickHouse `otel.otel_traces` and `otel.otel_logs`, and the services `frontend`, `checkout`, `payment`, `cart` and neighbours.
  Change checks and fixtures together when the collector pipeline changes.
- The collector pushes over OTLP every 60 seconds, so datasources declare `scrapeInterval: 60s`; use `$__rate_interval` or a window of three minutes or more, never `[1m]`.
- There is no backfill and no `up` metric: a series a dashboard needs must come from the shop's traffic and `place_order`.
- In the Playwright data the old "pod" dimension is `service_name` over `checkout|payment`, and "route" is `span_name`.
