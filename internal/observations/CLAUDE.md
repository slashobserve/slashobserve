# Observations

`Service` is the one writer of observations, blocks, snapshots and RCA revisions, and moves them only through their machines.

- An RCA revision's `state` is computed on read by `rcaState`; `RCAMachine` (`rca_machine.go`) decides its actions.
- `allowedRCAActions` leaves out `share` wherever `public.Service.CreateRCALink` refuses it.
- A person who can only comment adds a requested block, which an editor keeps or discards.
- `Snapshot` follows the block rule (`visibleTo`): a snapshot is read through a block the caller can see, an RCA revision that holds it, or by an editor; anyone else gets `ErrNotFound`.
- The `ChatObservations` query is the one link between a chat and the observation that shares its title.
  `Service.Update` renames the chat only for the chat's requester, and `RenameFromChat` renames the observation only when the caller may update it.
- `Move` goes through `folders.MayMoveInto` and `placement.refuseRestrictedAnswerMove`.
