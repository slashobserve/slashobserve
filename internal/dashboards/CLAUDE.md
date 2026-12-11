# Dashboards and builds

## Saves

- A save validates with `spec.Parse`, then runs every panel query through `internal/queryproxy` outside any transaction.
- A `Partial` save runs only what `ChangedSince` finds changed against the stored parent, never what the caller claims, unless `needsFullCheck` sees a `time` change or a `$__dashboard` title change.
- `Merge` merges a stale save with `spec.Merge3` onto the latest version, checks it with the latest as parent, and tries three times in all; HTTP enables it only for `"merge": "auto"`.
- `freezeResized` (`responsive.go`) sets `responsive: false` on a panel whose `w` or `h` changed; creates, imports, duplicates and restores never freeze.
- `CarryUnverified` (`unverified.go`) is the only rule for `dashboard_versions.unverified`, and `CarryUnchanged` is its partial-check sibling; `panelUnchanged` and `variableUnchanged` define a change, so a title or `gridPos` edit is not one.
  An unchanged panel that started failing stays verified until a full save runs.
- Each unverified item carries a `reason` (`unverified_reason.go`), and an item both carried and newly accepted keeps `carried`.
- Restore and duplicate copy the source's `unverified` list and run no query.

## Query terms

- `insertVersion` is the one writer of a dashboard's `query_terms` row, through `termsindex.Write`, in the version's transaction, for every create and bump; the terms come from `queryterms.Of` over the saved Spec before the transaction opens (`store.indexed`), and a `newVersion` without them is an error.
- The upsert keeps the row of the latest version only and replaces it only for a higher `(version, extractor)`, so an out-of-order write or the backfill never replaces newer terms.
- `BackfillTerms` (the `query_terms_backfill` job, with the observations one, once per workspace) indexes up to 200 dashboards with no row, an older extractor or an older version; a stored Spec that does not decode is written as an empty row with `unparsed` 1, so it is never picked again.
- The datasource types come from `placement.Guard.DatasourceTypes`, which reads the registry under `datasource.Access{System: true}`, so a type is known whoever saves.

## Builds

- The run's `draft` output on `run_outputs` (one per run, `run_outputs_draft_key`) holds the build with its progress fields in `body`, so nothing parses the Spec to show progress.
- Fence every build write on the claim epoch (`status = 'running' AND claim_epoch = @claim_epoch`).
- A build save or rebase also compares the build it read (`BuildRevision`: `saves` and `base_version`, or no build) in SQL, so a write that lost a race answers `ErrBuildChanged` and never overwrites; `AgentRequestBuildHeld` tells it from `ErrBuildLost`.
  `BuildSave.Expected` is the build the caller derived its Spec from, the agent tools re-read and re-apply up to three times (`savingBuild`), and `RebaseBuild` re-reads up to three times.
- Every build save with a parent is a partial check, and placement moves change only `gridPos`, so they run no query.
- `CommitBuild` writes the version and deletes the build in one transaction and runs no query.
  The delete matches the build it read (`DeleteCommittedAgentRequestBuild`), so a save that landed after the read rolls the commit back as `ErrBuildChanged` and `CommitBuild` reads the build again, three times in all.
  Build writes and `AgentRequestBuildHeld` also need a run with no committed version or proposal, so a save after the commit answers `ErrBuildLost` and writes no build.
- `CommitBuild` proposes every revise build whose requester can comment (`Commit.Proposal`), with `Checked` set because the build's queries were checked as it was saved and a run session may run none; the proposal belongs to the run (`proposals.run_id`), so a retry folds into it.
  It `awaits` the requester when they can edit and `mustPropose` does not hold, else the editors; only a new dashboard's build saves a version.
- `CheckOf` is the one rule for a proposal revision's `query_check`: the data panels `ChangedSince` the save's base, and those not in the save's `unverified`; a build proposal reads the build's list, any other proposal what `CheckProposal` ran.
- `commitBuild` is the one funnel of every commit path; only a create build passes through `closeLines` (`closelines.go`).
- `RebaseBuild` (`build.go`) rebases only when `spec.Merge3` has no conflicts, checks changed panels, and moves the base with the epoch-fenced `RebaseAgentRequestBuild`.
  After a commit conflict a clean rebase retries `CommitBuild` once; otherwise the build is discarded and the run restarts once from the latest version.
- A newer version on a stopped revision's save answers 409 `version_conflict`; nothing rebases it.
- An Admin reads another person's build only through `ViewBuild`, which keeps the dashboard-visible check (`TestAnAdminDoesNotReadTheBuildOfADashboardInSomeonesPersonalFolder`).

## Deletes

- A delete cascades versions, threads, agent requests and the import record.
- The `delete_dashboard_findings` `BEFORE DELETE` trigger removes chat-only answers first, because the run cascade's `delete_unsaved_findings` would otherwise update a sibling run the same cascade is deleting; no test pins that order, so read both triggers in the baseline migration before changing either.
