package revisions

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/llm/catalogue"
)

const (
	continuesKeyIndex = "agent_requests_continues_key"
	successorKeyIndex = "agent_requests_successor_key"
)

var ErrNotRequester = errors.New("only the person or key that asked can do this")

type buildState struct {
	state       BuildState
	build       *buildProgressJSON
	continuedBy *string
	retriedBy   *string
	proposalID  *string
	proposal    proposalOutcome
	madeCalls   bool
}

type proposalOutcome struct {
	state         *string
	mergedVersion *int
	withdrawn     bool
}

func newBuildState(row dbsqlc.ListAgentRequestBuildStateRow) buildState {
	state := buildState{state: buildStateOf(buildFactsOf(row)), madeCalls: row.MadeCalls}
	if row.Saves.Valid {
		state.build = &buildProgressJSON{
			Saves:         int(row.Saves.Int32),
			Panels:        int(row.Panels.Int32),
			PlannedPanels: int(row.PlannedPanels.Int32),
			Title:         &row.Title,
			UpdatedAt:     httpapi.FormatTime(row.UpdatedAt.Time),
			State:         state.state,
			ExpiresAt:     buildExpiry(row),
		}
	}
	if row.ContinuedBy.Valid {
		id := row.ContinuedBy.String()
		state.continuedBy = &id
	}
	if row.RetriedBy.Valid {
		id := row.RetriedBy.String()
		state.retriedBy = &id
	}
	if row.ProposalID.Valid {
		id := row.ProposalID.String()
		state.proposalID = &id
		state.proposal = proposalOutcomeOf(row)
	}
	return state
}

func proposalOutcomeOf(row dbsqlc.ListAgentRequestBuildStateRow) proposalOutcome {
	out := proposalOutcome{withdrawn: row.ProposalWithdrawn}
	if row.ProposalState != "" {
		out.state = &row.ProposalState
	}
	if row.ProposalMergedVersion > 0 {
		v := int(row.ProposalMergedVersion)
		out.mergedVersion = &v
	}
	return out
}

func (s buildState) progressFor(requester, caller auth.Principal) *buildProgressJSON {
	if s.build == nil || sameActor(requester, caller) {
		return s.build
	}
	hidden := *s.build
	hidden.Title = nil
	return &hidden
}

func (s *Service) buildStates(ctx context.Context, ids []pgtype.UUID) (map[pgtype.UUID]buildState, error) {
	states := make(map[pgtype.UUID]buildState, len(ids))
	if len(ids) == 0 {
		return states, nil
	}
	rows, err := s.db.Queries().ListAgentRequestBuildState(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list agent request build state: %w", err)
	}
	for _, row := range rows {
		states[row.ID] = newBuildState(row)
	}
	return states, nil
}

func newFacts(state State, source Source, dashboardID pgtype.UUID, buildSaved bool, build buildState, requester, mayStart, mayEdit, asOfBarred bool) runFacts {
	f := runFacts{
		state:       state,
		source:      source,
		onDashboard: dashboardID.Valid,
		requester:   requester,
		mayStart:    mayStart,
		mayEdit:     mayEdit,
		asOfBarred:  asOfBarred,
		buildSaved:  buildSaved,
		stale:       build.state == BuildStale,
		continued:   build.continuedBy != nil,
		retried:     build.retriedBy != nil,
		madeCalls:   build.madeCalls,
	}
	if build.build != nil {
		f.buildPanels = build.build.Panels
	}
	return f
}

func factsOf(row dbsqlc.AgentRequest, build buildState, by auth.Principal, mayStart, mayEdit bool) runFacts {
	f := newFacts(State(row.State), SourceOf(row), row.DashboardID, row.BuildSavedAt.Valid, build, isRequester(row, by), mayStart, mayEdit, asOfBars(row.AsOf, by))
	f.archived = row.ArchivedAt.Valid
	f.concluding = row.ConcludeRequestedAt.Valid
	f.failure = FailureCode(row.FailureCode.String)
	f.inChat = row.ChatID.Valid
	return f
}

type startChecks struct {
	service *Service
	by      auth.Principal
	seen    map[RunTarget]bool
	edits   map[pgtype.UUID]bool
}

func (s *Service) newStartChecks(by auth.Principal) *startChecks {
	return &startChecks{service: s, by: by, seen: map[RunTarget]bool{}, edits: map[pgtype.UUID]bool{}}
}

func (c *startChecks) mayEdit(ctx context.Context, state State, dashboardID pgtype.UUID) (bool, error) {
	if !dashboardID.Valid || !slices.Contains(RunMachine.From(ActionKeepBuild), string(state)) {
		return true, nil
	}
	if may, ok := c.edits[dashboardID]; ok {
		return may, nil
	}
	access, err := c.service.access.Dashboard(ctx, c.by, dashboardID)
	switch {
	case err == nil:
		may := access.Shown().Edit
		c.edits[dashboardID] = may
		return may, nil
	case errors.Is(err, folders.ErrNotFound), errors.Is(err, folders.ErrNoAccess), errors.Is(err, folders.ErrForbidden):
		c.edits[dashboardID] = false
		return false, nil
	}
	return false, err
}

func (c *startChecks) may(ctx context.Context, state State, source Source, ran RunTarget) (bool, error) {
	if !state.Terminal() || !(runFacts{source: source, onDashboard: ran.DashboardID.Valid}).retryable() {
		return false, nil
	}
	key := retryTarget(source, ran)
	if may, ok := c.seen[key]; ok {
		return may, nil
	}
	err := c.service.checkRun(ctx, key, c.by)
	may := err == nil
	switch {
	case err == nil,
		errors.Is(err, ErrForbidden), errors.Is(err, ErrDashboardNotFound), errors.Is(err, ErrObservationNotFound), errors.Is(err, folders.ErrProvisioned),
		errors.Is(err, folders.ErrNotFound), errors.Is(err, folders.ErrNoAccess), errors.Is(err, folders.ErrForbidden):
		c.seen[key] = may
		return may, nil
	}
	return false, err
}

func (s *Service) factsFor(ctx context.Context, row dbsqlc.AgentRequest, build buildState, by auth.Principal) (runFacts, error) {
	checks := s.newStartChecks(by)
	mayStart, err := checks.may(ctx, State(row.State), SourceOf(row), targetOf(row))
	if err != nil {
		return runFacts{}, err
	}
	mayEdit, err := checks.mayEdit(ctx, State(row.State), row.DashboardID)
	if err != nil {
		return runFacts{}, err
	}
	return factsOf(row, build, by, mayStart && s.viewOf(ctx, row, by) == viewFull, mayEdit), nil
}

func (s *Service) continueBlocker(ctx context.Context, row dbsqlc.AgentRequest, by auth.Principal) error {
	states, err := s.buildStates(ctx, []pgtype.UUID{row.ID})
	if err != nil {
		return err
	}
	if !slices.Contains(allowedActions(factsOf(row, states[row.ID], by, false, true)), ActionContinue) {
		return s.refusal(ctx, row, states[row.ID], by, ActionContinue, "")
	}
	return nil
}

func (s *Service) refusal(ctx context.Context, row dbsqlc.AgentRequest, build buildState, by auth.Principal, a Action, reason string) error {
	facts, err := s.factsFor(ctx, row, build, by)
	if err != nil {
		return err
	}
	return refusalOf(facts, a, reason)
}

func (s *Service) refusalNow(ctx context.Context, id pgtype.UUID, by auth.Principal, a Action, reason string) error {
	row, err := s.GetByID(ctx, id)
	if err != nil {
		return err
	}
	states, err := s.buildStates(ctx, []pgtype.UUID{id})
	if err != nil {
		return err
	}
	return s.refusal(ctx, row, states[id], by, a, reason)
}

func (s *Service) requesterRow(ctx context.Context, id pgtype.UUID, by auth.Principal) (dbsqlc.AgentRequest, error) {
	row, err := s.GetObserve(ctx, id, by)
	if err == nil {
		err = s.checkVisible(ctx, row.DashboardID, by)
	}
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	if !isRequester(row, by) {
		return dbsqlc.AgentRequest{}, ErrNotRequester
	}
	return row, nil
}

func canceledOrFinished(row dbsqlc.AgentRequest) (dbsqlc.AgentRequest, error) {
	if State(row.State) == StateCanceled || State(row.State) == StateCanceling {
		return row, nil
	}
	return dbsqlc.AgentRequest{}, ErrRequestFinished
}

func (s *Service) Cancel(ctx context.Context, id pgtype.UUID, by auth.Principal) (dbsqlc.AgentRequest, error) {
	row, err := s.requesterRow(ctx, id, by)
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	if !slices.Contains(allowedActions(factsOf(row, buildState{}, by, false, true)), ActionCancel) {
		return s.canceledOrRefused(ctx, row, by)
	}
	requesterID, err := db.ParseUUID(by.ID)
	if err != nil {
		return dbsqlc.AgentRequest{}, fmt.Errorf("requester id: %w", err)
	}
	var out dbsqlc.AgentRequest
	err = s.db.InTxWithSavepoints(ctx, func(q *dbsqlc.Queries, savepoint db.Savepoint) error {
		updated, err := q.CancelAgentRequest(ctx, dbsqlc.CancelAgentRequestParams{
			CanceledByKind: pgtype.Text{String: string(by.Kind), Valid: true},
			CanceledByID:   requesterID,
			CanceledByName: pgtype.Text{String: by.Name, Valid: true},
			Message:        CanceledMessage,
			FromStates:     RunMachine.From(ActionCancel),
			ID:             row.ID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			current, err := q.GetAgentRequestByID(ctx, row.ID)
			if err != nil {
				return fmt.Errorf("get agent request: %w", err)
			}
			out, err = canceledOrFinished(current)
			return err
		}
		if err != nil {
			return fmt.Errorf("cancel agent request: %w", err)
		}
		out = updated.AgentRequest
		if updated.AgentRequest.State == updated.PriorState {
			return nil
		}
		return s.recordEnded(ctx, q, savepoint, updated.AgentRequest, ActionCancel)
	})
	if errors.Is(err, ErrRequestFinished) {
		return dbsqlc.AgentRequest{}, s.refusalNow(ctx, row.ID, by, ActionCancel, "")
	}
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	return out, nil
}

// Conclude asks a running investigation to stop reading and save its finding; its worker learns it from the next lease renewal.
// An investigation that failed at its budget concludes in a successor that starts with the request already made, so the returned run is new.
func (s *Service) Conclude(ctx context.Context, id pgtype.UUID, by auth.Principal) (dbsqlc.AgentRequest, error) {
	row, err := s.requesterRow(ctx, id, by)
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	if State(row.State) == StateFailed && SourceOf(row) == SourceInvestigate {
		return s.continueInvestigation(ctx, row, by, ActionConclude, continuation{conclude: true, extraCalls: ConcludeExtraCalls})
	}
	if State(row.State) == StateRunning && row.ConcludeRequestedAt.Valid {
		return row, nil
	}
	if !slices.Contains(allowedActions(factsOf(row, buildState{}, by, false, true)), ActionConclude) {
		return dbsqlc.AgentRequest{}, s.refusalNow(ctx, row.ID, by, ActionConclude, "")
	}
	out, err := s.db.Queries().RequestAgentRequestConclude(ctx, dbsqlc.RequestAgentRequestConcludeParams{ID: row.ID, FromStates: RunMachine.From(ActionConclude)})
	if errors.Is(err, pgx.ErrNoRows) {
		return dbsqlc.AgentRequest{}, s.refusalNow(ctx, row.ID, by, ActionConclude, "")
	}
	if err != nil {
		return dbsqlc.AgentRequest{}, fmt.Errorf("ask agent request to conclude: %w", err)
	}
	return out, nil
}

func (s *Service) canceledOrRefused(ctx context.Context, row dbsqlc.AgentRequest, by auth.Principal) (dbsqlc.AgentRequest, error) {
	out, err := canceledOrFinished(row)
	if err != nil {
		return dbsqlc.AgentRequest{}, s.refusalNow(ctx, row.ID, by, ActionCancel, "")
	}
	return out, nil
}

func (s *Service) Continue(ctx context.Context, id pgtype.UUID, by auth.Principal, note string) (dbsqlc.AgentRequest, error) {
	return s.ContinueWith(ctx, id, by, note, 0)
}

// ContinueWith continues a stopped build, or an investigation stopped at its call budget with extraCalls more model calls (0 is MaxExtraCalls).
func (s *Service) ContinueWith(ctx context.Context, id pgtype.UUID, by auth.Principal, note string, extraCalls int) (dbsqlc.AgentRequest, error) {
	row, err := s.requesterRow(ctx, id, by)
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	if SourceOf(row) == SourceInvestigate {
		if extraCalls <= 0 {
			extraCalls = MaxExtraCalls
		}
		return s.continueInvestigation(ctx, row, by, ActionContinue, continuation{note: note, extraCalls: min(extraCalls, MaxExtraCalls)})
	}
	if extraCalls > 0 {
		return dbsqlc.AgentRequest{}, ErrExtraCallsNotInvestigation
	}
	return s.continueBuild(ctx, row, by, note)
}

func (s *Service) continueBuild(ctx context.Context, row dbsqlc.AgentRequest, by auth.Principal, note string) (dbsqlc.AgentRequest, error) {
	if err := keepAsOf(row, by); err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	assignee := assigneeOf(row)
	if assignee.builtin() && !s.Available() {
		return dbsqlc.AgentRequest{}, ErrUnavailable
	}
	if err := s.continueBlocker(ctx, row, by); err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	if err := s.checkRun(ctx, targetOf(row), by); err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	ctx = WithTimeZone(ctx, row.TimeZone.String)
	ctx = WithAsOf(ctx, row.AsOf.Time)
	again, err := s.againScope(ctx, by, row)
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	var next dbsqlc.AgentRequest
	err = s.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		if err := checkContinuable(ctx, q, row); err != nil {
			return err
		}
		if err := checkAssignee(ctx, q, assignee, by); err != nil {
			return err
		}
		var err error
		threadMessage, threadContext := threadOf(row)
		if row.DashboardID.Valid {
			next, err = s.Enqueue(again, q, EnqueueParams{
				DashboardID:  row.DashboardID,
				CommentID:    row.CommentID,
				Prompt:       row.Prompt,
				PanelID:      row.PanelID.String,
				BaseVersion:  int(row.BaseVersion.Int32),
				By:           by,
				ContinuesID:  row.ID,
				ContinueNote: note,

				Assignee:        assignee,
				ThreadMessageID: threadMessage,
				ThreadContext:   threadContext,

				AppliesFindingID: row.AppliesFindingID,

				chat: againChat(row, by),
			})
		} else {
			next, err = s.enqueueObserve(again, q, by, row.Prompt, observeTurn{chat: againChat(row, by), continues: row.ID, note: note, from: optionalTime(row.ContextFrom), to: optionalTime(row.ContextTo)})
		}
		if err != nil {
			return err
		}
		moved, err := q.MoveAgentRequestBuild(ctx, dbsqlc.MoveAgentRequestBuildParams{FromStates: RunMachine.From(ActionContinue), FromID: row.ID, ToID: next.ID})
		if err != nil {
			return fmt.Errorf("move agent request build: %w", err)
		}
		if moved != 1 {
			return ErrNotContinuable
		}
		return notifyRevision(ctx, q, row)
	})
	if err = continueFailure(err); errors.Is(err, ErrNotContinuable) {
		return dbsqlc.AgentRequest{}, s.refusalNow(ctx, row.ID, by, ActionContinue, ReasonLostRace)
	}
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	return next, nil
}

// Resume starts a failed investigation, or a failed chat question that made calls, again in a new run that keeps what it read.
func (s *Service) Resume(ctx context.Context, id pgtype.UUID, by auth.Principal, note string) (dbsqlc.AgentRequest, error) {
	row, err := s.requesterRow(ctx, id, by)
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	return s.continueInvestigation(ctx, row, by, ActionResume, continuation{note: note})
}

type continuation struct {
	from       pgtype.UUID
	note       string
	extraCalls int
	conclude   bool
}

func (s *Service) continueInvestigation(ctx context.Context, row dbsqlc.AgentRequest, by auth.Principal, a Action, cont continuation) (dbsqlc.AgentRequest, error) {
	if err := keepAsOf(row, by); err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	assignee := assigneeOf(row)
	if assignee.builtin() && !s.Available() {
		return dbsqlc.AgentRequest{}, ErrUnavailable
	}
	states, err := s.buildStates(ctx, []pgtype.UUID{row.ID})
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	if !slices.Contains(allowedActions(factsOf(row, states[row.ID], by, false, true)), a) {
		return dbsqlc.AgentRequest{}, s.refusal(ctx, row, states[row.ID], by, a, "")
	}
	if err := checkAssignee(ctx, s.db.Queries(), assignee, by); err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	cont.from = row.ID
	next, err := s.resubmit(ctx, row, by, assignee, pgtype.UUID{}, cont)
	if err = continueFailure(err); errors.Is(err, ErrNotContinuable) {
		return dbsqlc.AgentRequest{}, s.refusalNow(ctx, row.ID, by, a, ReasonLostRace)
	}
	return next, err
}

func continueFailure(err error) error {
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode && (pgErr.ConstraintName == continuesKeyIndex || pgErr.ConstraintName == successorKeyIndex):
		return ErrNotContinuable
	case db.IsForeignKeyViolation(err):
		return ErrDashboardNotFound
	}
	return err
}

func (s *Service) Retry(ctx context.Context, id pgtype.UUID, by auth.Principal) (dbsqlc.AgentRequest, error) {
	row, err := s.GetObserve(ctx, id, by)
	if err == nil {
		err = s.checkVisible(ctx, row.DashboardID, by)
	}
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	if err := keepAsOf(row, by); err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	assignee := assigneeOf(row)
	if assignee.builtin() && !s.Available() {
		return dbsqlc.AgentRequest{}, ErrUnavailable
	}
	states, err := s.buildStates(ctx, []pgtype.UUID{row.ID})
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	build := states[row.ID]
	if !slices.Contains(allowedActions(factsOf(row, build, by, s.viewOf(ctx, row, by) == viewFull, true)), ActionRetry) {
		return dbsqlc.AgentRequest{}, s.refusal(ctx, row, build, by, ActionRetry, "")
	}
	if err := checkAssignee(ctx, s.db.Queries(), assignee, by); err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	retries := pgtype.UUID{}
	if state := State(row.State); (state == StateFailed || state == StateCanceled) && sameActor(requesterOf(row), by) {
		retries = row.ID
	}
	next, err := s.resubmit(ctx, row, by, assignee, retries, continuation{})
	if isRetriesConflict(err) {
		build.retriedBy = new(string)
		return dbsqlc.AgentRequest{}, s.refusal(ctx, row, build, by, ActionRetry, "")
	}
	return next, err
}

func isRetriesConflict(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode && pgErr.ConstraintName == successorKeyIndex
}

func (s *Service) resubmit(ctx context.Context, row dbsqlc.AgentRequest, by auth.Principal, assignee Assignee, retries pgtype.UUID, cont continuation) (dbsqlc.AgentRequest, error) {
	threadMessage, threadContext := threadOf(row)
	ctx, err := s.againScope(ctx, by, row)
	if err != nil {
		return dbsqlc.AgentRequest{}, err
	}
	switch SourceOf(row) {
	case SourceObserve:
		return s.submitObserve(ctx, by, row.Prompt, observeTurn{chat: againChat(row, by), retries: retries, continues: cont.from, note: cont.note, from: optionalTime(row.ContextFrom), to: optionalTime(row.ContextTo)})
	case SourceInvestigate:
		p := InvestigateParams{
			Prompt:      row.Prompt,
			By:          by,
			DashboardID: row.DashboardID,
			PanelID:     row.PanelID.String,
			From:        optionalTime(row.ContextFrom),
			To:          optionalTime(row.ContextTo),

			ObservationID:    investigatedObservation(row),
			ReuseObservation: true,
			RetriesID:        retries,
			ContinuesID:      cont.from,
			ContinueNote:     cont.note,
			ExtraCalls:       cont.extraCalls,
			Conclude:         cont.conclude,

			Assignee:        assignee,
			ThreadMessageID: threadMessage,
			ThreadContext:   threadContext,
			Point:           pointAgain(row, by),
			Ask:             threadMessage.Valid,
			Private:         AskedPrivately(row) || PrivateAsk(row),
			Investigate:     row.Investigation,

			chat: againChat(row, by),
		}
		if threadMessage.Valid && row.SubjectObservationID.Valid {
			inThread, err := s.mayComment(ctx, row.SubjectObservationID, by)
			if err != nil {
				return dbsqlc.AgentRequest{}, err
			}
			p = p.again(row, inThread)
		}
		return s.SubmitInvestigate(ctx, p)
	default:
		return s.submitFollowUp(ctx, EnqueueParams{
			DashboardID:     row.DashboardID,
			Prompt:          row.Prompt,
			By:              by,
			Assignee:        assignee,
			ThreadMessageID: threadMessage,
			ThreadContext:   threadContext,
			RetriesID:       retries,
			Point:           pointAgain(row, by),

			AppliesFindingID: row.AppliesFindingID,

			chat: againChat(row, by),
		}, nil)
	}
}

func (s *Service) againScope(ctx context.Context, by auth.Principal, row dbsqlc.AgentRequest) (context.Context, error) {
	ctx = WithTimeZone(ctx, row.TimeZone.String)
	ctx = WithAsOf(ctx, row.AsOf.Time)
	ctx = WithBuildNew(ctx, row.BuildNew)
	ctx = withRerunOf(ctx, row.RerunOf)
	ctx = withChoice(ctx, catalogue.Choice{Model: row.Model.String, Effort: row.Effort.String}, nil)
	refs, _, err := s.checkContext(withRowSubject(ctx, row), by, decodeContext(row.Context), true)
	if err != nil {
		return ctx, err
	}
	if len(refs) > 0 {
		ctx = WithContext(ctx, refs)
	}
	return WithScope(ctx, RunScopeOf(row)), nil
}

func withRowSubject(ctx context.Context, row dbsqlc.AgentRequest) context.Context {
	switch {
	case row.SubjectObservationID.Valid:
		return WithContextSubject(ctx, "observation", row.SubjectObservationID)
	case row.ObservationID.Valid:
		return WithContextSubject(ctx, "observation", row.ObservationID)
	case row.DashboardID.Valid:
		return WithContextSubject(ctx, "dashboard", row.DashboardID)
	}
	return ctx
}

func (p InvestigateParams) again(row dbsqlc.AgentRequest, inThread bool) InvestigateParams {
	if inThread {
		p.ObservationID = row.SubjectObservationID
		return p
	}
	p.ThreadMessageID, p.ThreadContext, p.Ask, p.Point = pgtype.UUID{}, "", false, Point{}
	p.Private, p.chat = true, chatChoice{mode: newChat}
	return p
}

func pointAgain(row dbsqlc.AgentRequest, by auth.Principal) Point {
	if AskedPrivately(row) && !sameActor(requesterOf(row), by) {
		return Point{}
	}
	return Point{Anchor: row.Anchor, BlockID: row.BlockID}
}

func investigatedObservation(row dbsqlc.AgentRequest) pgtype.UUID {
	if AskedPrivately(row) || !row.ObservationID.Valid {
		return row.SubjectObservationID
	}
	return row.ObservationID
}

func threadOf(row dbsqlc.AgentRequest) (message pgtype.UUID, transcript string) {
	if !row.ThreadMessageID.Valid || row.ChatID.Valid {
		return pgtype.UUID{}, ""
	}
	return row.ThreadMessageID, row.ThreadContext.String
}

func checkContinuable(ctx context.Context, q *dbsqlc.Queries, row dbsqlc.AgentRequest) error {
	_, err := q.GetAgentRequestBuild(ctx, row.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotContinuable
	}
	if err != nil {
		return fmt.Errorf("get agent request build: %w", err)
	}
	if !row.DashboardID.Valid {
		return nil
	}
	_, err = q.GetDashboardLatestVersion(ctx, row.DashboardID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrDashboardNotFound
	case err != nil:
		return fmt.Errorf("read latest dashboard version: %w", err)
	}
	return nil
}

func (s *Service) queuePosition(ctx context.Context, row dbsqlc.AgentRequest) (*int, error) {
	if State(row.State) != StateQueued {
		return nil, nil
	}
	before, err := s.db.Queries().CountQueuedAgentRequestsBefore(ctx, dbsqlc.CountQueuedAgentRequestsBeforeParams{CreatedAt: row.CreatedAt, ID: row.ID})
	if err != nil {
		return nil, fmt.Errorf("count queued agent requests before: %w", err)
	}
	position := int(before) + 1
	return &position, nil
}
