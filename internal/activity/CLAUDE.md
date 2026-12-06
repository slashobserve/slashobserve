# Activity log

- `Append` is the only writer of `activity` and runs inside the transaction of the change it records.
- An activity `data` object carries ids, numbers, enums, titles and the version summary, never prompt, comment, annotation or finding text, query text or Spec JSON.
- Read with `WHERE xid < pg_snapshot_xmin(pg_current_snapshot())`, ordered and cursored by `(xid, seq)`, never `seq` alone, with the horizon and the scan in one statement.
  `seq` is only the public event id (`id:` in SSE, `Last-Event-ID`).
- The dashboard stream's frames never carry `seq`.
- A row's folder follows its owner (`activity.Owner`); a row with no folder is visible only to its actor and Admins.
- `Append` takes a shared advisory lock on the owner and never locks the owner's row (`TestAnAppendTakesNoDashboardRowLock`), because a delete holds that row and cascades.
- A move updates the owner row, then runs `activity.Move` (the lock taken exclusively), then appends `*.moved` (`TestAConcurrentAppendFollowsAMove`).
- A transaction writes or locks the owner's row before it appends, never after.
- `folders.AudienceOf` is the one definition of a reader's folders, Admin flag and identity; reads filter by `Levels.Visible()` in SQL.

## Inbox

- The inbox reads the same log, not a second store.
- The `inbox_reason` SQL function is the one place that decides why an event needs a person.
- A `saved_agent.woke` or `saved_agent.wake_refused` row lists in `data.notify` who may get its item, and `inbox_reason` ANDs that with the reader's folder visibility, so a person on the Tell list who cannot view the agent's observation folder sees no item and no unread count; a row with no folder is for its actor and Admins only.
- `inbox_cursors` holds one `(xid, seq)` per person and only moves forward.
