# auditfolder

Seeds the starter dashboards the server ships into each workspace's Admins-only Audit folder.

## How a workspace is seeded

- A starter dashboard is a `dashboards` row with `created_via = 'starter'`.
- The reserved workspace setting `starter_import` records `folder_id`, `imported_at` and `keys`.
  `keys` lists one `{key, dashboard_id}` per starter the workspace has been given.
  The key is the starter's file name under `dashboards/`, never its title, so a renamed starter is still found.
- `Seed` runs for a workspace when it is created and, through `Start`, for every served workspace at boot.
- Each run adds the shipped starters whose key is not in `keys`, then brings the listed ones up to the release.
  A starter shipped in a later release therefore appears in an existing workspace.
- A starter someone deleted keeps its key and is not added back.
  A deleted Audit folder is not made again either.
- A starter whose latest version someone else wrote is left alone.
- The key is recorded in the same transaction that creates the dashboard, so a failed or partial run is finished by the next one without adding anything twice.

## Rules

- Never read a starter by title.
- `starter_content` is the old record of all this and is no longer read or written.
