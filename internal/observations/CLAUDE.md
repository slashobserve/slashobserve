# Observations

`Service` is the one writer of observations, blocks, snapshots and RCA revisions, and moves them only through their machines.

- An RCA revision's `state` is computed on read by `rcaState`; `RCAMachine` (`rca_machine.go`) decides its actions.
- `allowedRCAActions` leaves out `share` wherever `public.Service.CreateRCALink` refuses it.
- A person who can only comment adds a requested block, which an editor keeps or discards.
- `Snapshot` follows the block rule (`visibleTo`): a snapshot is read through a block the caller can see, an RCA revision that holds it, or by an editor; anyone else gets `ErrNotFound`.
- The `ChatObservations` query is the one link between a chat and the observation that shares its title.
  `Service.Update` renames the chat only for the chat's requester, and `RenameFromChat` renames the observation only when the caller may update it.
- `Move` goes through `folders.MayMoveInto` and `placement.refuseRestrictedAnswerMove`.
- An observation's `query_terms` row is written only by `Service`, in the block write's transaction after `LockObservation`, and holds the terms of every `live` panel block and of the evidence of each answer a live run block holds (`HeldAnswerEvidence`: no cites, no text block of the run) at version 0; the row lock is the guard, so the upsert always replaces an observation's row.
  `createObservation` writes the empty row, and `reindex` runs after a panel block, a run block or a run's text block is inserted, updated, kept or deleted.
  `HoldAnswer` and `ReleaseAnswer` reindex too, after the answer row names or stops naming the observation; terms can still keep an answer's evidence after it is deleted or its run is, until the next reindex.
- An answer is never copied into blocks: `WriteConclusion` only finds or creates the observation and checks the saver may add to it, and `HoldAnswer` adds the run block that shows it.
  `ReleaseAnswer` deletes a run block only when it cites nothing and the observation is not the run's own, so publishing an RCA, which compares blocks, sees a withdraw.
  `BackfillTerms` takes the same `LockObservation` before it recomputes, so it never replaces what a block write just stored.
- Publishing expands a live run block that cites no blocks into the answer it holds, read as the publisher through `ReadAnswersWith` (the answers service's `ForRequest`), only when that answer was saved into this observation and the run left no text block of its own.
  Its evidence is frozen through the same `Freezer` as panel blocks, so a revision still stores only text and snapshot items and a public RCA link runs no query.
