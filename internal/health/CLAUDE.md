# Dashboard health

- The `dashboard_health` job runs hourly in each served workspace (`scheduler.PerWorkspace` in `internal/app/app.go`), stops after `runBudget` (8 minutes, under the scheduler's 10 minute lease) and checks the dashboards of the context's workspace with `CheckSpec` over the last 7 days and no user.
- `DashboardsDueForHealth` is the one due rule, so no dashboard is checked twice in one run.
- `duplicate_title` and `unopened` are computed on read, never stored.
- A repair's prompt starts with `repairprompt.Prefix`, which the health list matches.
- A dashboard has one repair at a time (`repairs.Admit`).
- `dashboard_views` is written by `POST /dashboards/{id}/views` for people only.
