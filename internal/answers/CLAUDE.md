# Answers

An answer is an adapter over an observation (see the root guide's product rules).

- A save in a run with an observation writes the conclusion through `observations.Service.WriteConclusion` in the finding's own transaction, so a failure leaves neither.
- A save in a run without one is a chat-only answer: `observation_id` is NULL, and no observation or `finding.created` event exists.
- `SaveAsObservation` is the only way such an answer becomes an observation; it locks the row, is idempotent, and only the requester may call it.
- `findings.answer_id` is an answer's public id: its run's id, or its own for an answer saved without a run, set only by `InsertFinding`; it has no foreign key, so it outlives the run when a dashboard delete takes the run (`TestAnAnswerKeepsItsRunIdAsItsPublicIdAfterItsDashboardIsDeleted`).
- `kept_at` says the answer is saved in its observation; `HideFrom` on a withdraw unsets only an observation that is not kept.
- The insert never writes `findings.folder_id` (`TestASaveWithoutARunFilesTheAnswerAsItsOwnObservation` checks); placement and access come from the observation (`observations.Service.Placement`).
- An unsaved answer on a dashboard is read only while the reader can still view that dashboard (the `ViewBuild` rule).
- Every evidence id a claim, a cause's `panels` or a hypothesis cites is checked against the saved panels (`SaveInput.CheckEvidenceRefs`), and each cause's `reads` is counted once at save (`SettleReads`); `strength` is read from the root cause, never stored.
- Datasource names in `checked_datasources` and `datasource_name` come only from `NameDatasourcesWith` as the reader can read them, on every read, never stored; a datasource the reader cannot read stays a uid.
- `findings.existing` stores only each cited item's kind, id, grade and why; `ResolveExistingWith` fills title, url, folder, owner and change time on every read, and `existingIfViewable` drops an item the reader cannot view, so a rename or a move shows at once.
- `ShareTargets` lists only observations in folders where the requester has Comment (`observations.ListFilter.Commentable`), and marks `refused` by the same restriction rule the share applies.
