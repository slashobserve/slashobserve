# Answers

An answer is an adapter over an observation (see the root guide's product rules).

- An answer is its run's one `answer` output in `run_outputs`, and every read goes through the `run_answers` view, whose columns keep the old `findings` names (`TestEveryFindingReadsTheSameThroughItsAnswerOutput`).
- Each write changes the answer output and its `findings` row in one statement, so a server from before the move still reads the row during an upgrade; no query reads `findings`.
- A server from before the move writes only `findings`, so the migration that drops `findings` first copies each row without a matching answer output, body and `ref_id` included, the way 00091 does.
- An answer saved without a run gets a system run under the answer's own id in `InsertFinding`, and an answer whose run is deleted while it sits in an observation moves to such a run, taking the run's run block in that observation with it (`delete_unsaved_findings`).
- A save in a run with an observation checks the observation through `observations.Service.WriteConclusion`, then, once the answer row names it, `HoldAnswer` adds the run's `run` block (the system run's for an answer saved without a run), all in the finding's own transaction, so a failure leaves neither.
  Nothing is copied into text or panel blocks; copies made before v0.1.8 stay ordinary blocks, and `HoldAnswer` adds no run block beside them.
- `HideFrom` removes, through `ReleaseAnswer`, the run block that only showed the answer: one that cites nothing in an observation that is not the run's own.
- A save in a run without one is a chat-only answer: `observation_id` is NULL, and no observation or `finding.created` event exists.
- `SaveAsObservation` is the only way such an answer becomes an observation; it locks the row, is idempotent, and only the requester may call it.
- `answer_id` is an answer's public id: its run's id, or its own for an answer saved without a run, set only by `InsertFinding`; it has no foreign key, so it outlives the run when a dashboard delete takes the run (`TestAnAnswerKeepsItsRunIdAsItsPublicIdAfterItsDashboardIsDeleted`).
- `kept_at` says the answer is saved in its observation; `HideFrom` on a withdraw unsets only an observation that is not kept.
- The insert never writes `findings.folder_id` (`TestASaveWithoutARunFilesTheAnswerAsItsOwnObservation` checks); placement and access come from the observation (`observations.Service.Placement`).
- An unsaved answer on a dashboard is read only while the reader can still view that dashboard (the `ViewBuild` rule).
- Every evidence id a claim, a cause's `panels` or a hypothesis cites is checked against the saved panels (`SaveInput.CheckEvidenceRefs`), and each cause's `reads` is counted once at save (`SettleReads`); `strength` is read from the root cause, never stored.
- Datasource names in `checked_datasources` and `datasource_name` come only from `NameDatasourcesWith` as the reader can read them, on every read, never stored; a datasource the reader cannot read stays a uid.
- `existing` stores only each cited item's kind, id, grade and why; `ResolveExistingWith` fills title, url, folder, owner and change time on every read, and `existingIfViewable` drops an item the reader cannot view, so a rename or a move shows at once.
- `ShareTargets` lists only observations in folders where the requester has Comment (`observations.ListFilter.Commentable`), and marks `refused` by the same restriction rule the share applies.
- An answer is named by its run: `Answer.ID` is the run id, and `RowID` is the answer's own id (`finding_id` in its output) that SQL and locks use; an answer whose run was deleted keeps its row id as `ID`.
  `finding.created`, `finding.apply` and a refused read name that run (target kind `run`; 00099 lets `activity_type_target_check` take `finding.created` on a run), and `run.share` and `run.withdraw` carry no `finding_id`.
  `GetFinding` takes either id, so a read, `SaveAsDashboard`, an apply and `applies_finding_id` accept the id a finding had before v0.1.8 until v0.1.9; inputs that store a finding id resolve it to `RowID` first.
- `GET /observe/{id}/answer`, `POST /observe/{id}/answer/dashboard` and the evidence data route are the current routes; the `/findings` routes are gone and answer 404.
