# Harness supervisor

`Supervisor` runs the built-in agent's child process (`slashobserve-harness`, built from `harness/`).

- The sidecar is the only runtime: start-up fails when `FindBinary` finds no binary and a model provider is configured, so a source build needs `make harness`.
- The child's environment is only `HARNESS_*`, `PATH`, `HOME` and `TZ`, with a fresh `sob_` token per child (`TestSupervisorNeverLogsTheToken`).
- `Authenticate` is the one check of that token.
- Stop with SIGTERM and a 10 second grace; restart with a 1 to 30 second backoff.
- When the child exits, its running runs are released (`claims.ReleaseHeld`).
- `relay` turns the child's output into server log lines with `component=harness`.
