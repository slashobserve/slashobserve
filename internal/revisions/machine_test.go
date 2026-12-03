package revisions

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/activity"
)

func TestRunMachineIsSound(t *testing.T) {
	if err := RunMachine.Check(); err != nil {
		t.Fatal(err)
	}
}

func TestRunMachineQueriesAndEvents(t *testing.T) {
	if got := RunMachine.From(ActionCancel); !slices.Equal(got, []string{"queued", "running", "canceling"}) {
		t.Errorf("From(cancel) = %v", got)
	}
	if got := RunMachine.From(ActionClaim); !slices.Equal(got, []string{"queued", "running"}) {
		t.Errorf("From(claim) = %v", got)
	}
	if got := RunMachine.From(ActionExpire); !slices.Equal(got, []string{"queued", "running"}) {
		t.Errorf("From(expire) = %v", got)
	}
	events := []struct {
		a    Action
		to   State
		want string
	}{
		{ActionRelease, StateQueued, "run.released"},
		{ActionClaim, StateRunning, "run.started"},
		{ActionKeepBuild, StateFailed, "run.kept"},
		{ActionKeepBuild, StateCanceled, "run.kept"},
		{ActionCancel, StateCanceling, "run.canceling"},
		{ActionCancel, StateCanceled, "run.canceled"},
		{ActionCancel, StateSucceeded, "run.succeeded"},
		{ActionExhaust, StateFailed, "run.failed"},
		{ActionExpire, StateFailed, "run.failed"},
		{ActionExpire, StateSucceeded, "run.succeeded"},
		{ActionEnqueue, StateQueued, "run.queued"},
	}
	for _, e := range events {
		if got := RunMachine.EventFor(e.a, e.to); got != e.want {
			t.Errorf("EventFor(%s, %s) = %q, want %q", e.a, e.to, got, e.want)
		}
	}
}

func TestRunMachineEventsAreKnownActivityTypes(t *testing.T) {
	for state, ev := range RunMachine.Arrive {
		if !activity.Known(ev) {
			t.Errorf("arrival event %q of %s is not a known activity type", ev, state)
		}
	}
	for _, mv := range RunMachine.Moves {
		if mv.Event != "" && !activity.Known(mv.Event) {
			t.Errorf("event %q of %s is not a known activity type", mv.Event, mv.Action)
		}
	}
}

func TestRunMachineOffersOnlyWhatTheWireDocuments(t *testing.T) {
	want := []Action{ActionCancel, ActionConclude, ActionKeepBuild, ActionContinue, ActionResume, ActionRetry, ActionRerun, ActionPin, ActionArchive}
	if got := RunMachine.Offered(); !slices.Equal(got, want) {
		t.Errorf("Offered = %v, want %v", got, want)
	}
}

func TestAllowedActions(t *testing.T) {
	base := func(mod func(*runFacts)) runFacts {
		f := runFacts{state: StateFailed, source: SourcePrompt, onDashboard: true, requester: true, mayStart: true, mayEdit: true, buildPanels: 3}
		mod(&f)
		return f
	}
	cases := []struct {
		name  string
		facts runFacts
		want  []Action
	}{
		{"queued by the requester", base(func(f *runFacts) { f.state = StateQueued; f.source = SourceObserve; f.buildPanels = 0 }), []Action{ActionCancel, ActionPin, ActionArchive}},
		{"running for a non-requester who may start", base(func(f *runFacts) { f.state = StateRunning; f.requester = false }), []Action{}},
		{"canceling keeps cancel as a no-op", base(func(f *runFacts) { f.state = StateCanceling; f.buildPanels = 0 }), []Action{ActionCancel, ActionPin, ActionArchive}},
		{"running suggest takes no cancel", base(func(f *runFacts) { f.state = StateRunning; f.source = SourceSuggest; f.buildPanels = 0 }), []Action{ActionPin, ActionArchive}},
		{"failed prompt with an unsaved build", base(func(*runFacts) {}), []Action{ActionKeepBuild, ActionContinue, ActionRetry, ActionPin, ActionArchive}},
		{"the same run for a non-requester who may start", base(func(f *runFacts) { f.requester = false }), []Action{ActionRetry}},
		{"the same run barred by its as_of", base(func(f *runFacts) { f.asOfBarred = true }), []Action{ActionKeepBuild, ActionPin, ActionArchive}},
		{"the same run for a non-requester who may not", base(func(f *runFacts) { f.requester = false; f.mayStart = false }), []Action{}},
		{"the same run for the requester who may not start", base(func(f *runFacts) { f.mayStart = false }), []Action{ActionKeepBuild, ActionContinue, ActionPin, ActionArchive}},
		{"canceled observe already continued", base(func(f *runFacts) {
			f.state = StateCanceled
			f.source = SourceObserve
			f.onDashboard = false
			f.buildPanels = 0
			f.continued = true
		}), []Action{ActionPin, ActionArchive}},
		{"failed investigate", base(func(f *runFacts) { f.source = SourceInvestigate; f.buildPanels = 0 }), []Action{ActionRetry, ActionPin, ActionArchive}},
		{"failed investigate with a build is never continued", base(func(f *runFacts) { f.source = SourceInvestigate }), []Action{ActionKeepBuild, ActionRetry, ActionPin, ActionArchive}},
		{"succeeded comment", base(func(f *runFacts) { f.state = StateSucceeded; f.source = SourceComment; f.buildPanels = 0 }), []Action{ActionPin, ActionArchive}},
		{"succeeded comment for a non-requester who may start", base(func(f *runFacts) {
			f.state = StateSucceeded
			f.source = SourceComment
			f.buildPanels = 0
			f.requester = false
		}), []Action{}},
		{"failed prompt with an unsaved build for a requester who cannot edit", base(func(f *runFacts) { f.mayEdit = false }), []Action{ActionContinue, ActionRetry, ActionPin, ActionArchive}},
		{"failed prompt with a stale build continues and is not kept", base(func(f *runFacts) { f.stale = true }), []Action{ActionContinue, ActionRetry, ActionPin, ActionArchive}},
		{"archived takes no pin", base(func(f *runFacts) { f.archived = true }), []Action{ActionKeepBuild, ActionContinue, ActionRetry, ActionArchive}},
		{"failed with the build saved", base(func(f *runFacts) { f.buildSaved = true }), []Action{ActionRetry, ActionPin, ActionArchive}},
		{"failed prompt with an unsaved build already retried", base(func(f *runFacts) { f.retried = true }), []Action{ActionKeepBuild, ActionPin, ActionArchive}},
		{"failed prompt without a dashboard", base(func(f *runFacts) { f.onDashboard = false; f.buildPanels = 0 }), []Action{ActionPin, ActionArchive}},
		{"succeeded observe retries", base(func(f *runFacts) { f.state = StateSucceeded; f.source = SourceObserve; f.buildPanels = 0 }), []Action{ActionRetry, ActionPin, ActionArchive}},
		{"failed suggest", base(func(f *runFacts) { f.source = SourceSuggest; f.buildPanels = 0 }), []Action{ActionPin, ActionArchive}},
		{"running investigation concludes for its requester", base(func(f *runFacts) { f.state = StateRunning; f.source = SourceInvestigate; f.buildPanels = 0 }), []Action{ActionCancel, ActionConclude, ActionPin, ActionArchive}},
		{"running investigation already asked to conclude", base(func(f *runFacts) {
			f.state = StateRunning
			f.source = SourceInvestigate
			f.buildPanels = 0
			f.concluding = true
		}), []Action{ActionCancel, ActionPin, ActionArchive}},
		{"running investigation for a non-requester", base(func(f *runFacts) { f.state = StateRunning; f.source = SourceInvestigate; f.requester = false }), []Action{}},
		{"running prompt takes no conclude", base(func(f *runFacts) { f.state = StateRunning; f.buildPanels = 0 }), []Action{ActionCancel, ActionPin, ActionArchive}},
		{"investigation stopped at its ceiling continues with more calls", base(func(f *runFacts) { f.source = SourceInvestigate; f.buildPanels = 0; f.failure = FailureCallCeiling }), []Action{ActionConclude, ActionContinue, ActionRetry, ActionPin, ActionArchive}},
		{"investigation stopped at the cost limit continues", base(func(f *runFacts) { f.source = SourceInvestigate; f.buildPanels = 0; f.failure = FailureBudgetExhausted }), []Action{ActionConclude, ActionContinue, ActionRetry, ActionPin, ActionArchive}},
		{"investigation failed on the provider resumes", base(func(f *runFacts) { f.source = SourceInvestigate; f.buildPanels = 0; f.failure = FailureRateLimited }), []Action{ActionResume, ActionRetry, ActionPin, ActionArchive}},
		{"investigation already continued neither continues nor resumes", base(func(f *runFacts) {
			f.source = SourceInvestigate
			f.buildPanels = 0
			f.failure = FailureCallCeiling
			f.continued = true
		}), []Action{ActionPin, ActionArchive}},
		{"canceled investigation does not continue", base(func(f *runFacts) {
			f.state = StateCanceled
			f.source = SourceInvestigate
			f.buildPanels = 0
			f.failure = FailureCallCeiling
		}), []Action{ActionRetry, ActionPin, ActionArchive}},
		{"investigation barred by its as_of", base(func(f *runFacts) {
			f.source = SourceInvestigate
			f.failure = FailureProviderError
			f.asOfBarred = true
			f.buildPanels = 0
		}), []Action{ActionPin, ActionArchive}},
		{"build run failed on the provider does not resume", base(func(f *runFacts) { f.failure = FailureProviderError }), []Action{ActionKeepBuild, ActionContinue, ActionRetry, ActionPin, ActionArchive}},
		{"chat question from Home failed on the provider after calls resumes", base(func(f *runFacts) {
			f.source, f.inChat, f.onDashboard, f.buildPanels, f.madeCalls, f.failure = SourceObserve, true, false, 0, true, FailureProviderError
		}), []Action{ActionResume, ActionRetry, ActionRerun, ActionPin, ActionArchive}},
		{"chat question from Home stopped at its call limit resumes", base(func(f *runFacts) {
			f.source, f.inChat, f.onDashboard, f.buildPanels, f.madeCalls, f.failure = SourceObserve, true, false, 0, true, FailureModelCallLimit
		}), []Action{ActionResume, ActionRetry, ActionRerun, ActionPin, ActionArchive}},
		{"chat question from Home that failed before any call only retries", base(func(f *runFacts) {
			f.source, f.inChat, f.onDashboard, f.buildPanels, f.failure = SourceObserve, true, false, 0, FailureRateLimited
		}), []Action{ActionRetry, ActionRerun, ActionPin, ActionArchive}},
		{"chat question from Home refused by the model never resumes", base(func(f *runFacts) {
			f.source, f.inChat, f.onDashboard, f.buildPanels, f.madeCalls, f.failure = SourceObserve, true, false, 0, true, FailureRefused
		}), []Action{ActionRetry, ActionRerun, ActionPin, ActionArchive}},
		{"chat question from Home whose requester lost access never resumes", base(func(f *runFacts) {
			f.source, f.inChat, f.onDashboard, f.buildPanels, f.madeCalls, f.failure = SourceObserve, true, false, 0, true, FailureRequesterForbidden
		}), []Action{ActionRetry, ActionRerun, ActionPin, ActionArchive}},
		{"chat question from Home with a build continues instead of resuming", base(func(f *runFacts) {
			f.source, f.inChat, f.onDashboard, f.madeCalls, f.failure = SourceObserve, true, false, true, FailureProviderError
		}), []Action{ActionKeepBuild, ActionContinue, ActionRetry, ActionRerun, ActionPin, ActionArchive}},
		{"chat question from Home for a non-requester", base(func(f *runFacts) {
			f.source, f.inChat, f.onDashboard, f.buildPanels, f.madeCalls, f.failure, f.requester = SourceObserve, true, false, 0, true, FailureProviderError, false
		}), []Action{ActionRetry}},
		{"a chat investigation re-runs for its requester", base(func(f *runFacts) { f.source = SourceInvestigate; f.buildPanels = 0; f.inChat = true }), []Action{ActionRetry, ActionRerun, ActionPin, ActionArchive}},
		{"a chat ask from Home re-runs once it succeeded", base(func(f *runFacts) {
			f.state = StateSucceeded
			f.source = SourceObserve
			f.buildPanels = 0
			f.inChat = true
		}), []Action{ActionRetry, ActionRerun, ActionPin, ActionArchive}},
		{"a chat investigation never re-runs for anyone else", base(func(f *runFacts) {
			f.source = SourceInvestigate
			f.buildPanels = 0
			f.inChat = true
			f.requester = false
		}), []Action{ActionRetry}},
		{"a chat revise never re-runs", base(func(f *runFacts) { f.inChat = true }), []Action{ActionKeepBuild, ActionContinue, ActionRetry, ActionPin, ActionArchive}},
		{"a running chat investigation does not re-run yet", base(func(f *runFacts) {
			f.state = StateRunning
			f.source = SourceInvestigate
			f.buildPanels = 0
			f.inChat = true
		}), []Action{ActionCancel, ActionConclude, ActionPin, ActionArchive}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := allowedActions(c.facts)
			if got == nil || !slices.Equal(got, c.want) {
				t.Errorf("allowedActions = %#v, want %#v", got, c.want)
			}
		})
	}
}

func TestNoOneAsksToExpireARun(t *testing.T) {
	for _, state := range allStates {
		f := runFacts{state: state, source: SourceObserve, requester: true, mayStart: true, buildPanels: 1}
		if slices.Contains(allowedActions(f), ActionExpire) {
			t.Errorf("allowedActions of a %s run contains expire", state)
		}
	}
}

func TestActionStrings(t *testing.T) {
	if got := actionStrings(nil); got == nil || len(got) != 0 {
		t.Errorf("actionStrings(nil) = %#v, want an empty non-nil slice", got)
	}
	if got := actionStrings([]Action{ActionCancel, ActionPin}); !slices.Equal(got, []string{"cancel", "pin"}) {
		t.Errorf("actionStrings = %v", got)
	}
}

func TestReportedResultKindCallsAFindingWithoutAnObservationAnAnswer(t *testing.T) {
	saved := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	for _, tt := range []struct {
		name        string
		stored      string
		observation pgtype.UUID
		want        ResultKind
	}{
		{"a finding kept on the run", "observation", pgtype.UUID{}, ResultAnswer},
		{"a finding in an observation", "observation", saved, ResultObservation},
		{"a version", "version", pgtype.UUID{}, ResultVersion},
		{"nothing", "none", pgtype.UUID{}, ResultNone},
		{"a proposal", "proposal", saved, ResultProposal},
	} {
		if got := ReportedResultKind(tt.stored, tt.observation); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}
