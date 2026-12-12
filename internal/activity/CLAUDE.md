# Activity log

- `Append` (and `AppendAdmin`, which calls it) is the only writer of `activity` and runs inside the transaction of the change it records, in the context's workspace.
- An activity `data` object holds ids, numbers, enums, titles and the version summary, never prompt, comment, annotation or finding text, query text or Spec JSON; nothing checks it, so review each new type for it.
- Read with `WHERE xid < pg_snapshot_xmin(pg_current_snapshot())`, ordered and cursored by `(xid, seq)`, never `seq` alone, with the horizon and the scan in one statement.
  `seq` is only the public event id (`id:` in SSE, `Last-Event-ID`), and the dashboard stream never sends it.
- A stream with no `Last-Event-ID` starts at the newest row older than that horizon, and a transaction of any database in the cluster holds the horizon back, so it may replay rows committed just before it opened; tests match frames by content and never assume the next frame is the next row.
- A row's folder follows its owner (`activity.Owner`); a row with no folder is visible only to its actor and Admins.
- `Append` takes a shared advisory lock on the owner and never locks the owner's row (`TestAnAppendTakesNoDashboardRowLock`), because a delete holds that row and cascades.
- A move updates the owner row, then runs `activity.Move` (the lock taken exclusively), then appends `*.moved` (`TestAConcurrentAppendFollowsAMove` in `internal/dashboards`).
- A transaction writes or locks the owner's row before it appends, never after.
- `folders.AudienceOf` is the one definition of a reader's folders, Admin flag and identity; reads filter by `Levels.Visible()` in SQL.

## Inbox

- The inbox reads the same log, not a second store.
- The `inbox_reason` SQL function is the one place that decides why an event needs a person.
- A `saved_agent.wake_refused` or `saved_agent.found` row lists in `data.notify` who may get its item (a `saved_agent.woke` row lists nobody; its run's finding tells instead), and `inbox_reason` ANDs that with the reader's folder visibility, so a person on the Tell list who cannot view the agent's observation folder sees no item and no unread count (`TestATellRecipientWhoCannotViewTheAgentsFolderGetsNoItemAndNoCount` and `TestAFindingIsToldOnlyToTellRecipientsWhoCanViewTheAgentsFolder` in `internal/studio`).
- `saved_agent.found` is appended once, when a woken run first ends succeeded with a finding that reports something; a person's Continue of that run tells nobody, and the thread-reply sweep never appends it.
- A person's `person_state` row of kind `inbox_cursor` holds one `(read_xid, read_seq)` per workspace and only moves forward; their `inbox_item` rows hold the per-item unread and done marks.
