package dashboards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/events"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/origin"
	"github.com/slashobserve/slashobserve/internal/placement"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/pkg/spec"
)

var (
	ErrBuildLost       = errors.New("the build no longer belongs to this attempt")
	ErrBuildNotFound   = errors.New("build not found")
	ErrNoBuild         = fmt.Errorf("%w", ErrBuildNotFound)
	ErrBuildEmpty      = errors.New("the build has no panels")
	ErrBuildNotSavable = errors.New("the request is no longer a failed request with an unsaved build")
	ErrBuildChanged    = errors.New("the build changed while this save ran")
)

const (
	rebaseTries = 3
	commitTries = 3
)

type Build struct {
	RequestID     pgtype.UUID
	DashboardID   pgtype.UUID
	BaseVersion   int
	FolderID      pgtype.UUID
	Spec          *spec.Dashboard
	Unverified    Unverified
	PlannedPanels int
	Summary       string
	Saves         int
	UpdatedAt     time.Time

	requestedByKind string
	requestedByID   pgtype.UUID
	origin          origin.Origin
}

func (b Build) Progress() BuildProgress {
	return buildProgress(b.Spec, b.PlannedPanels)
}

type BuildRevision struct {
	Found       bool
	Saves       int
	BaseVersion int
}

func (b Build) Revision() BuildRevision {
	return BuildRevision{Found: true, Saves: b.Saves, BaseVersion: b.BaseVersion}
}

func revisionOf(b Build, found bool) BuildRevision {
	if !found {
		return BuildRevision{}
	}
	return b.Revision()
}

type BuildSave struct {
	RequestID     pgtype.UUID
	ClaimEpoch    int
	DashboardID   pgtype.UUID
	BaseVersion   int
	FolderID      pgtype.UUID
	Spec          []byte
	Summary       string
	PlannedPanels *int
	Expected      *BuildRevision
}

func (s *Service) SaveBuild(ctx context.Context, by auth.Principal, in BuildSave) (Build, error) {
	fallback := defaultCreateSummary
	var folder pgtype.UUID
	if in.DashboardID.Valid {
		access, err := s.need(ctx, by, in.DashboardID, folders.NeedComment)
		if err != nil {
			return Build{}, err
		}
		fallback, folder = defaultUpdateSummary, access.Folder.ID
	} else {
		target, err := s.creationTarget(ctx, by, in.FolderID)
		if err != nil {
			return Build{}, err
		}
		folder = target.folder.ID
	}
	if in.PlannedPanels != nil {
		if issues := validatePlannedPanels(*in.PlannedPanels); len(issues) > 0 {
			return Build{}, &InvalidSpecError{Issues: issues}
		}
	}
	stored, found, err := s.Build(ctx, in.RequestID)
	if err != nil {
		return Build{}, err
	}
	if in.Expected != nil && *in.Expected != revisionOf(stored, found) {
		return Build{}, ErrBuildChanged
	}
	planned := stored.PlannedPanels
	if in.PlannedPanels != nil {
		planned = *in.PlannedPanels
	}
	prev, prevUnverified, err := s.buildParent(ctx, in, stored, found)
	if err != nil {
		return Build{}, err
	}
	summary, parsed, canonical, err := validateSave(in.Spec, in.Summary, fallback, prev)
	if err != nil {
		return Build{}, err
	}
	carried, err := s.verify(ctx, by, prev, prevUnverified, parsed, prev != nil)
	if err != nil {
		return Build{}, err
	}
	progress := buildProgress(parsed, planned)
	row, err := s.store.saveBuild(ctx, in, folder, canonical, carried, summary, progress, stored, found)
	if err != nil {
		return Build{}, err
	}
	return Build{
		RequestID:     in.RequestID,
		DashboardID:   in.DashboardID,
		BaseVersion:   in.BaseVersion,
		FolderID:      row.folderID,
		Spec:          parsed,
		Unverified:    carried,
		PlannedPanels: planned,
		Summary:       summary,
		Saves:         int(row.saves),
		UpdatedAt:     row.updatedAt.Time.UTC(),
	}, nil
}

func (s *Service) buildParent(ctx context.Context, in BuildSave, stored Build, found bool) (*spec.Dashboard, Unverified, error) {
	switch {
	case found:
		return stored.Spec, stored.Unverified, nil
	case in.DashboardID.Valid:
		prev, err := s.VersionSpec(ctx, in.DashboardID, in.BaseVersion)
		if err != nil {
			return nil, Unverified{}, err
		}
		unverified, err := s.store.unverified(ctx, in.DashboardID, in.BaseVersion)
		return prev, unverified, err
	}
	return nil, Unverified{}, nil
}

func (s *Service) Build(ctx context.Context, requestID pgtype.UUID) (Build, bool, error) {
	row, err := s.store.db.Queries().GetAgentRequestBuild(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Build{}, false, nil
	}
	if err != nil {
		return Build{}, false, fmt.Errorf("get agent request build: %w", err)
	}
	build, err := buildOf(row.AgentRequestID, row.DashboardID, row.BaseVersion, row.Spec, row.Unverified, int(row.PlannedPanels), row.Summary, row.Saves, row.UpdatedAt)
	build.FolderID = row.FolderID
	return build, err == nil, err
}

func (s *Service) viewRow(ctx context.Context, requestID pgtype.UUID) (Build, bool, error) {
	row, err := s.store.db.Queries().GetAgentRequestBuildView(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Build{}, false, nil
	}
	if err != nil {
		return Build{}, false, fmt.Errorf("get agent request build view: %w", err)
	}
	build, err := buildOf(row.AgentRequestID, row.DashboardID, row.BaseVersion, row.Spec, row.Unverified, int(row.PlannedPanels), row.Summary, row.Saves, row.UpdatedAt)
	if err != nil {
		return Build{}, false, err
	}
	build.requestedByKind = row.RequestedByKind
	build.requestedByID = row.RequestedByID
	build.origin = origin.Origin{Kind: origin.Kind(row.Origin.String), Client: row.OriginClient.String}
	return build, true, nil
}

func buildOf(requestID, dashboardID pgtype.UUID, baseVersion pgtype.Int4, rawSpec, rawUnverified []byte, plannedPanels int, summary string, saves int32, updatedAt pgtype.Timestamptz) (Build, error) {
	d, err := decodeSpec(rawSpec)
	if err != nil {
		return Build{}, err
	}
	unverified, err := decodeUnverified(rawUnverified)
	if err != nil {
		return Build{}, err
	}
	return Build{
		RequestID:     requestID,
		DashboardID:   dashboardID,
		BaseVersion:   int(baseVersion.Int32),
		Spec:          d,
		Unverified:    unverified,
		PlannedPanels: plannedPanels,
		Summary:       summary,
		Saves:         int(saves),
		UpdatedAt:     updatedAt.Time.UTC(),
	}, nil
}

func (s *Service) ViewBuild(ctx context.Context, by auth.Principal, requestID pgtype.UUID) (Build, error) {
	build, found, err := s.viewRow(ctx, requestID)
	if err != nil {
		return Build{}, err
	}
	if !found {
		return Build{}, ErrNoBuild
	}
	mine := build.requestedByKind == string(by.Kind) && build.requestedByID.String() == by.ID
	if !mine && !by.Role.AtLeast(auth.RoleAdmin) {
		return Build{}, ErrBuildNotFound
	}
	if !build.DashboardID.Valid {
		return build, nil
	}
	access, err := s.access.Dashboard(ctx, by, build.DashboardID)
	if errors.Is(err, folders.ErrNotFound) || errors.Is(err, folders.ErrNoAccess) {
		return Build{}, ErrBuildNotFound
	}
	if err != nil {
		return Build{}, err
	}
	if !access.Abilities.Has(folders.NeedView) {
		return Build{}, ErrBuildNotFound
	}
	return build, nil
}

type Commit struct {
	Dashboard Dashboard
	Version   Version
	Replayed  bool
	Proposal  *ProposalRef
}

func (s *Service) CommitBuild(ctx context.Context, by auth.Principal, requestID pgtype.UUID, claimEpoch int) (Commit, error) {
	for try := 1; ; try++ {
		commit, err := s.commitOnce(ctx, by, requestID, claimEpoch)
		if !errors.Is(err, ErrBuildChanged) || try == commitTries {
			return commit, err
		}
	}
}

func (s *Service) commitOnce(ctx context.Context, by auth.Principal, requestID pgtype.UUID, claimEpoch int) (Commit, error) {
	if commit, replayed, err := s.replayedCommit(ctx, by, requestID, claimEpoch); err != nil || replayed {
		return commit, err
	}
	build, found, err := s.Build(ctx, requestID)
	if err != nil {
		return Commit{}, err
	}
	if !found {
		return Commit{}, ErrBuildNotFound
	}
	return s.commitRead(ctx, by, build, claimEpoch)
}

func (s *Service) commitRead(ctx context.Context, by auth.Principal, build Build, claimEpoch int) (Commit, error) {
	note, err := s.describeBuild(ctx, build)
	if err != nil {
		return Commit{}, err
	}
	commitFenced := commitBuildFenced(ctx, build, claimEpoch)
	build.Summary = note.summary
	if build.DashboardID.Valid {
		access, err := s.need(ctx, by, build.DashboardID, folders.NeedView)
		if err != nil {
			return Commit{}, err
		}
		if access.Provisioned {
			return Commit{}, folders.ErrProvisioned
		}
		if access.Abilities.Comment && s.proposer != nil {
			return s.proposeBuild(ctx, by, build, access, func(q *dbsqlc.Queries) error {
				return commitFenced(q, committedProposal, pgtype.UUID{}, 0)
			})
		}
	}
	dash, ver, replayed, err := s.commitBuild(ctx, by, build, note, func(q *dbsqlc.Queries, dashboardID pgtype.UUID, version int) error {
		return commitFenced(q, committedVersion, dashboardID, version)
	})
	if err != nil {
		return Commit{}, err
	}
	return Commit{Dashboard: dash, Version: ver, Replayed: replayed}, nil
}

const (
	committedVersion  = "version"
	committedProposal = "proposal"
)

// The delete matches the build the commit read, so a save that landed after that read rolls the commit back as ErrBuildChanged instead of being dropped with the build.
// The marker takes the run row lock, so a terminal sweep waits for this commit and then reads the marker from the row it re-reads; keep it last to hold that lock briefly.
func commitBuildFenced(ctx context.Context, read Build, claimEpoch int) func(q *dbsqlc.Queries, kind string, dashboardID pgtype.UUID, version int) error {
	requestID := read.RequestID
	deleted := dbsqlc.DeleteCommittedAgentRequestBuildParams{AgentRequestID: requestID, ExpectedSaves: httpapi.Int32(read.Saves), ClaimEpoch: httpapi.Int32(claimEpoch)}
	if read.DashboardID.Valid {
		deleted.ExpectedBaseVersion = pgtype.Int4{Int32: httpapi.Int32(read.BaseVersion), Valid: true}
	}
	return func(q *dbsqlc.Queries, kind string, dashboardID pgtype.UUID, version int) error {
		n, err := q.DeleteCommittedAgentRequestBuild(ctx, deleted)
		if err != nil {
			return fmt.Errorf("delete agent request build: %w", err)
		}
		if n == 0 {
			return missedBuildWrite(ctx, q, requestID, claimEpoch)
		}
		marker := dbsqlc.MarkAgentRequestCommittedParams{Kind: kind, ID: requestID, ClaimEpoch: httpapi.Int32(claimEpoch)}
		if kind == committedVersion {
			marker.DashboardID = dashboardID
			marker.Version = pgtype.Int4{Int32: httpapi.Int32(version), Valid: true}
		}
		n, err = q.MarkAgentRequestCommitted(ctx, marker)
		if err != nil {
			return fmt.Errorf("mark agent request committed: %w", err)
		}
		if n == 0 {
			return ErrBuildLost
		}
		return nil
	}
}

func (s *Service) replayedCommit(ctx context.Context, by auth.Principal, requestID pgtype.UUID, claimEpoch int) (Commit, bool, error) {
	dash, ver, saved, err := s.store.savedByRequest(ctx, requestID, pgtype.UUID{})
	if err != nil {
		return Commit{}, false, err
	}
	if saved {
		if err := s.DiscardBuild(ctx, requestID, claimEpoch); err != nil {
			return Commit{}, false, err
		}
		dash, err = s.placed(ctx, by, dash)
		if err != nil {
			return Commit{}, false, err
		}
		return Commit{Dashboard: dash, Version: ver, Replayed: true}, true, nil
	}
	return s.proposedByRun(ctx, by, requestID, claimEpoch)
}

func (s *Service) proposeBuild(ctx context.Context, by auth.Principal, build Build, access folders.DashboardAccess, deleteBuild func(q *dbsqlc.Queries) error) (Commit, error) {
	if err := s.refuseRemovals(ctx, build.DashboardID, build.BaseVersion, build.Spec); err != nil {
		return Commit{}, err
	}
	base, err := s.VersionSpec(ctx, build.DashboardID, build.BaseVersion)
	if err != nil {
		return Commit{}, err
	}
	ref, err := s.proposer(ctx, by, ProposeInput{
		DashboardID: build.DashboardID,
		BaseVersion: build.BaseVersion,
		Spec:        build.Spec,
		Summary:     build.Summary,
		RequestID:   build.RequestID,
		Partial:     true,
		Checked:     true,
		QueryCheck:  CheckOf(base, build.Spec, build.Unverified),
		Awaits:      awaitsFor(ctx, access.Abilities),
		InTx:        deleteBuild,
	})
	if err != nil {
		return Commit{}, err
	}
	dash, _, err := s.store.latest(ctx, build.DashboardID)
	if err != nil {
		return Commit{}, err
	}
	return Commit{Dashboard: dash.WithAccess(access), Proposal: &ref}, nil
}

func awaitsFor(ctx context.Context, a folders.Abilities) Awaits {
	if mustPropose(ctx, a) {
		return AwaitsEditors
	}
	return AwaitsRequester
}

func (s *Service) proposedByRun(ctx context.Context, by auth.Principal, requestID pgtype.UUID, claimEpoch int) (Commit, bool, error) {
	row, err := s.store.db.Queries().GetRunProposal(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Commit{}, false, nil
	}
	if err != nil {
		return Commit{}, false, fmt.Errorf("get run proposal: %w", err)
	}
	access, err := s.need(ctx, by, row.DashboardID, folders.NeedView)
	if err != nil {
		return Commit{}, false, err
	}
	dash, _, err := s.store.latest(ctx, row.DashboardID)
	if err != nil {
		return Commit{}, false, err
	}
	if err := s.DiscardBuild(ctx, requestID, claimEpoch); err != nil {
		return Commit{}, false, err
	}
	return Commit{Dashboard: dash.WithAccess(access), Proposal: &ProposalRef{ID: row.ID.String(), Revision: int(row.Revision)}}, true, nil
}

func (s *Service) DiscardBuild(ctx context.Context, requestID pgtype.UUID, claimEpoch int) error {
	_, err := s.store.db.Queries().DeleteAgentRequestBuild(ctx, dbsqlc.DeleteAgentRequestBuildParams{AgentRequestID: requestID, ClaimEpoch: httpapi.Int32(claimEpoch)})
	if err != nil {
		return fmt.Errorf("delete agent request build: %w", err)
	}
	return nil
}

func (s *Service) RebaseBuild(ctx context.Context, by auth.Principal, requestID pgtype.UUID, claimEpoch int) (int, bool, error) {
	for try := 1; ; try++ {
		onto, rebased, err := s.rebaseOnce(ctx, by, requestID, claimEpoch)
		if !errors.Is(err, ErrBuildChanged) || try == rebaseTries {
			return onto, rebased, err
		}
	}
}

func (s *Service) rebaseOnce(ctx context.Context, by auth.Principal, requestID pgtype.UUID, claimEpoch int) (int, bool, error) {
	build, found, err := s.Build(ctx, requestID)
	if err != nil || !found || !build.DashboardID.Valid {
		return 0, false, err
	}
	_, latest, err := s.Get(ctx, build.DashboardID)
	if err != nil {
		return 0, false, err
	}
	if latest.Number == build.BaseVersion {
		return latest.Number, true, nil
	}
	base, err := s.VersionSpec(ctx, build.DashboardID, build.BaseVersion)
	if err != nil {
		return 0, false, err
	}
	merge, err := spec.Merge3(base, latest.Spec, build.Spec)
	if err != nil || len(merge.Conflicts) > 0 {
		return 0, false, err
	}
	merged := merge.Dashboard
	carried, err := s.verify(ctx, by, latest.Spec, latest.Unverified, merged, true)
	var invalid *InvalidSpecError
	if errors.As(err, &invalid) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	rebased := Build{RequestID: requestID, BaseVersion: latest.Number, Spec: merged, Unverified: carried, PlannedPanels: build.PlannedPanels}
	if err := s.store.rebaseBuild(ctx, rebased, build.Revision(), claimEpoch); err != nil {
		return 0, false, err
	}
	return latest.Number, true, nil
}

func (s *Service) SaveStoppedBuild(ctx context.Context, by auth.Principal, requestID pgtype.UUID) (Dashboard, Version, bool, error) {
	dash, ver, saved, err := s.store.savedByRequest(ctx, requestID, pgtype.UUID{})
	if err != nil {
		return Dashboard{}, Version{}, false, err
	}
	if saved {
		dash, err = s.placed(ctx, by, dash)
		if err != nil {
			return Dashboard{}, Version{}, false, err
		}
		return dash, ver, true, nil
	}
	build, found, err := s.viewRow(ctx, requestID)
	if err != nil {
		return Dashboard{}, Version{}, false, err
	}
	if !found {
		return Dashboard{}, Version{}, false, ErrBuildNotFound
	}
	progress := build.Progress()
	if progress.Panels == 0 {
		return Dashboard{}, Version{}, false, ErrBuildEmpty
	}
	if build.origin.Kind != "" {
		ctx = origin.With(ctx, build.origin)
	}
	return s.commitBuild(ctx, by, build, versionNote{summary: stoppedSummary(progress)}, func(q *dbsqlc.Queries, dashboardID pgtype.UUID, version int) error {
		kept, err := revisions.KeepBuild(ctx, q, requestID, dashboardID, version)
		if err != nil {
			return err
		}
		if !kept {
			return ErrBuildNotSavable
		}
		deleted, err := q.DeleteStoppedAgentRequestBuild(ctx, requestID)
		if err != nil {
			return fmt.Errorf("delete stopped agent request build: %w", err)
		}
		if deleted != 1 {
			return ErrBuildNotSavable
		}
		return nil
	})
}

func (s *Service) commitBuild(ctx context.Context, by auth.Principal, build Build, note versionNote, inTx func(q *dbsqlc.Queries, dashboardID pgtype.UUID, version int) error) (Dashboard, Version, bool, error) {
	if !build.DashboardID.Valid {
		closed, err := closeLines(build.Spec)
		if err != nil {
			s.logger.ErrorContext(ctx, "could not close the lines of a build", logattrs.Failure("close_lines_failed", err, slog.String("request_id", build.RequestID.String()))...)
		} else {
			build.Spec = closed
		}
	}
	canonical, err := json.Marshal(build.Spec)
	if err != nil {
		return Dashboard{}, Version{}, false, fmt.Errorf("marshal spec: %w", err)
	}
	in := newVersion{spec: build.Spec, canonical: canonical, summary: note.summary, restoredFrom: note.restoredFrom, author: authorOf(by), requestID: build.RequestID, origin: origin.From(ctx), unverified: build.Unverified}
	if !build.DashboardID.Valid {
		return s.commitCreate(ctx, by, build.FolderID, in, inTx)
	}
	return s.commitRevision(ctx, by, build, in, inTx)
}

func (s *Service) commitCreate(ctx context.Context, by auth.Principal, folder pgtype.UUID, in newVersion, inTx func(q *dbsqlc.Queries, dashboardID pgtype.UUID, version int) error) (Dashboard, Version, bool, error) {
	target, err := s.creationTarget(ctx, by, folder)
	if err != nil {
		return Dashboard{}, Version{}, false, err
	}
	in.folder = target.folder
	dash, ver, err := s.store.createWith(ctx, in, func(q *dbsqlc.Queries, dash Dashboard, ver Version) error {
		id, err := db.ParseUUID(dash.ID)
		if err != nil {
			return fmt.Errorf("dashboard id: %w", err)
		}
		return inTx(q, id, ver.Number)
	})
	if errors.Is(err, errRequestSaved) {
		return s.replayedCreate(ctx, in.requestID)
	}
	if err != nil {
		return Dashboard{}, Version{}, false, err
	}
	dash.Abilities = target.abilities
	return dash, ver, false, nil
}

func (s *Service) commitRevision(ctx context.Context, by auth.Principal, build Build, in newVersion, inTx func(q *dbsqlc.Queries, dashboardID pgtype.UUID, version int) error) (Dashboard, Version, bool, error) {
	access, err := s.need(ctx, by, build.DashboardID, folders.NeedContent)
	if err != nil {
		return Dashboard{}, Version{}, false, err
	}
	prev, err := s.VersionSpec(ctx, build.DashboardID, build.BaseVersion)
	if err != nil {
		return Dashboard{}, Version{}, false, err
	}
	if freezeResized(prev, in.spec) {
		if in.canonical, err = json.Marshal(in.spec); err != nil {
			return Dashboard{}, Version{}, false, fmt.Errorf("marshal spec: %w", err)
		}
	}
	in.dashboardID = build.DashboardID
	in.parent = build.BaseVersion
	dash, ver, err := s.store.addVersionWith(ctx, in, func(q *dbsqlc.Queries, _ Dashboard, ver Version) error {
		return inTx(q, build.DashboardID, ver.Number)
	})
	switch {
	case errors.Is(err, errStaleParent):
		return Dashboard{}, Version{}, false, s.conflict(ctx, build.DashboardID)
	case errors.Is(err, errRequestSaved):
		dash, ver, found, err := s.store.savedByRequest(ctx, in.requestID, build.DashboardID)
		if err != nil {
			return Dashboard{}, Version{}, false, err
		}
		if !found {
			return Dashboard{}, Version{}, false, fmt.Errorf("revise dashboard: %w", errRequestSaved)
		}
		return dash.WithAccess(access), ver, true, nil
	case err != nil:
		return Dashboard{}, Version{}, false, err
	}
	return dash.WithAccess(access), ver, false, nil
}

func (st store) rebaseBuild(ctx context.Context, b Build, from BuildRevision, claimEpoch int) error {
	canonical, err := json.Marshal(b.Spec)
	if err != nil {
		return fmt.Errorf("marshal spec: %w", err)
	}
	params := dbsqlc.RebaseAgentRequestBuildParams{
		BaseVersion:         httpapi.Int32(b.BaseVersion),
		Spec:                canonical,
		Panels:              httpapi.Int32(b.Progress().Panels),
		AgentRequestID:      b.RequestID,
		ExpectedSaves:       httpapi.Int32(from.Saves),
		ExpectedBaseVersion: httpapi.Int32(from.BaseVersion),
		ClaimEpoch:          httpapi.Int32(claimEpoch),
	}
	if !b.Unverified.Empty() {
		if params.Unverified, err = json.Marshal(b.Unverified); err != nil {
			return fmt.Errorf("marshal unverified: %w", err)
		}
	}
	q := st.db.Queries()
	n, err := q.RebaseAgentRequestBuild(ctx, params)
	if err != nil {
		return fmt.Errorf("rebase agent request build: %w", err)
	}
	if n == 0 {
		return missedBuildWrite(ctx, q, b.RequestID, claimEpoch)
	}
	return nil
}

func missedBuildWrite(ctx context.Context, q *dbsqlc.Queries, requestID pgtype.UUID, claimEpoch int) error {
	held, err := q.AgentRequestBuildHeld(ctx, dbsqlc.AgentRequestBuildHeldParams{AgentRequestID: requestID, ClaimEpoch: httpapi.Int32(claimEpoch)})
	if err != nil {
		return fmt.Errorf("check the build's claim: %w", err)
	}
	if !held {
		return ErrBuildLost
	}
	return ErrBuildChanged
}

type savedBuild struct {
	saves     int32
	folderID  pgtype.UUID
	updatedAt pgtype.Timestamptz
}

func (st store) saveBuild(ctx context.Context, in BuildSave, folder pgtype.UUID, canonical []byte, unverified Unverified, summary string, progress BuildProgress, read Build, found bool) (savedBuild, error) {
	var stored []byte
	if !unverified.Empty() {
		var err error
		if stored, err = json.Marshal(unverified); err != nil {
			return savedBuild{}, fmt.Errorf("marshal unverified: %w", err)
		}
	}
	var row savedBuild
	err := st.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		if err := placement.Answer(ctx, q, in.RequestID, folder); err != nil {
			return err
		}
		var err error
		if found {
			row, err = updateBuild(ctx, q, in, read, canonical, stored, summary, progress)
		} else {
			row, err = insertBuild(ctx, q, in, canonical, stored, summary, progress)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return missedBuildWrite(ctx, q, in.RequestID, in.ClaimEpoch)
		}
		if err != nil {
			return err
		}
		if !in.DashboardID.Valid {
			return nil
		}
		ev := events.Event{
			Type:        events.TypeRevisionUpdated,
			DashboardID: in.DashboardID.String(),
			RevisionID:  in.RequestID.String(),
			Status:      "running",
			BuildSaves:  int(row.saves),
		}
		return events.Notify(ctx, q, 0, &ev)
	})
	return row, err
}

func insertBuild(ctx context.Context, q *dbsqlc.Queries, in BuildSave, canonical, unverified []byte, summary string, progress BuildProgress) (savedBuild, error) {
	params := dbsqlc.InsertAgentRequestBuildParams{
		AgentRequestID: in.RequestID,
		DashboardID:    in.DashboardID,
		FolderID:       in.FolderID,
		Spec:           canonical,
		Unverified:     unverified,
		Summary:        summary,
		PlannedPanels:  httpapi.Int32(progress.PlannedPanels),
		Panels:         httpapi.Int32(progress.Panels),
		ClaimEpoch:     httpapi.Int32(in.ClaimEpoch),
	}
	if in.DashboardID.Valid {
		params.BaseVersion = pgtype.Int4{Int32: httpapi.Int32(in.BaseVersion), Valid: true}
	}
	row, err := q.InsertAgentRequestBuild(ctx, params)
	if err != nil {
		return savedBuild{}, fmt.Errorf("insert agent request build: %w", err)
	}
	return savedBuild{saves: row.Saves, folderID: row.FolderID, updatedAt: row.UpdatedAt}, nil
}

func updateBuild(ctx context.Context, q *dbsqlc.Queries, in BuildSave, read Build, canonical, unverified []byte, summary string, progress BuildProgress) (savedBuild, error) {
	params := dbsqlc.UpdateAgentRequestBuildParams{
		Spec:           canonical,
		Unverified:     unverified,
		Summary:        summary,
		PlannedPanels:  httpapi.Int32(progress.PlannedPanels),
		Panels:         httpapi.Int32(progress.Panels),
		AgentRequestID: in.RequestID,
		ExpectedSaves:  httpapi.Int32(read.Saves),
		ClaimEpoch:     httpapi.Int32(in.ClaimEpoch),
	}
	if read.DashboardID.Valid {
		params.ExpectedBaseVersion = pgtype.Int4{Int32: httpapi.Int32(read.BaseVersion), Valid: true}
	}
	row, err := q.UpdateAgentRequestBuild(ctx, params)
	if err != nil {
		return savedBuild{}, fmt.Errorf("update agent request build: %w", err)
	}
	return savedBuild{saves: row.Saves, folderID: row.FolderID, updatedAt: row.UpdatedAt}, nil
}
