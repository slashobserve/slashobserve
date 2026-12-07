# Signals

The chat's scope and start page reads under `/signals`, deterministic and model-free.

- It reads only `Visible` datasources and answers a failing source in `unavailable` with a fixed message, never the error's text.
- `as_of` (Admins only) pins every read through `datasource.WithNow`; rollouts feed only the suggestions.
- `Series` and `CheckSeries` are the one read of a rule trigger (`internal/queryproxy/CLAUDE.md`).
- `Changed` runs only queries it builds itself (no caller text), under `readLimits` with one upstream slot per query, and keeps each datasource's reading 5 minutes per window; `Rank` and its floors are the one rule for what counts as a move.
- `Suggest` is the one builder of suggested questions, from template text with only names, times and titles filled in; a revise names only a dashboard the caller can comment on.
