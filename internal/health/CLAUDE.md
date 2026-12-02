# Dashboard health

- The `dashboard_health` job runs hourly, stops after 8 minutes (under the scheduler's 10 minute lease), checks 2 dashboards at once with `CheckSpec` over the last 7 days and no user.
- `DashboardsDueForHealth` is the one due rule, so no dashboard is checked twice in one run.
- `duplicate_title` and `unopened` are computed on read, never stored.
- A repair's prompt starts with `repairprompt.Prefix`, which the health list matches.
- A dashboard has one repair at a time (`repairs.Admit`).
- `dashboard_views` is written by `POST /dashboards/{id}/views` for people only.
