# Objects

`Registry` is the one list of object kinds a card can be read for; each kind lives in the package that owns the object (`Objects()` in `answers`, `dashboards`, `observations`, `proposals`, `savedsearches`, `datasource`, `signals`, `studio` and `conversations` for `chat` and `thread`) and is registered once in `internal/app/app.go`.

## Kinds

- A kind is `Name`, `Card` and `State`; `New` panics when two kinds share a name.
- `Card` checks access exactly as the object's own read route does, and answers `ErrNotFound` alike for a hidden, unknown or malformed id, so a card never tells a caller that an id exists.
- `State` returns the object's `lifecycle.View`: its state and the actions the caller may take now.
- A `panel` needs its `dashboard_id` and a `block` its `observation_id`; a `service` takes its `datasource_uid` only optionally (`ParentParams`, `optionalParent`).
- A link is a `Ref` the caller can describe next.

## Budgets

- A card holds at most `budget` bytes of title, text and links, `DefaultBudget` 2000 and between `MinBudget` and `MaxBudget`; the registry cuts it in `fit`, never the kind.
- The title is cut first to the budget, then the text to what is left, both on a rune with `…`, and links follow while they fit, at most `MaxLinksPerKind` of one kind, so the text survives before any link.

## Titles only Admins can read

- `Reader.TitleRule` is the one rule for titles in folders only Admins can read, used by cards, the list tools (`internal/agent/tools/restrictedtitles.go`) and what a run receives (`internal/transcript`).
  It picks `ListEveryTitle`, `LeaveOutRestrictedTitles`, `ListRestrictedTitles` or `RefuseRestrictedTitles` from the reader (`InRun`, `Everyone`, `ReadsAdmins`) and whether the call asked to include restricted titles; outside a run every title is listed (`TestTheTitleRuleFollowsTheRunsAudience`).
- `WithTitles` puts the rule on the context; `Registry.Card` replaces a card the rule leaves out with `withheld`, which keeps the ref and says only that an Admin's private chat can read it.
- `Exempt` shows a restricted card anyway; what a run receives exempts the folders it writes in and the objects it is about.

## Route

- `GET /objects/{kind}/card` (Viewer) and the MCP tool `describe` read the same `Check`, so the route, the tool and `observe describe` refuse the same input with the same words.
