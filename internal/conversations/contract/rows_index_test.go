package contract

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var pinnedBy = map[string][]string{
	"R1":  {"TestAPrivateAskIsReadOnlyByItsRequesterAndReadOnlyForAdmins", "TestTheFixtureAnswersAsRecorded"},
	"R2":  {"TestAnInvestigationFromAChatWithoutAnObservationStaysPrivateUntilSaved"},
	"R3":  {"TestSharingAnAnswerDoesWhatItsPreviewShowsAndAWithdrawKeepsASavedAnswer"},
	"R4":  {"TestAThreadMessageAsksWhoTheRecipientRuleSays", "internal/conversations/recipient_test.go:TestTheRecipientRuleMatchesTheSharedCases"},
	"R5":  {"TestAMentionRunRepliesOnceAndNeverResolvesItsThread", "internal/conversations/runreply_test.go:TestAMentionRunPostsOneServerWrittenReplyThatSaysHowItEnded"},
	"R6":  {"TestResendingWithTheSameClientIDStoresNothingNewAndStartsNothing"},
	"R7":  {"TestADeleteNeverDeadlocksWithThreadWrites"},
	"R8":  {"TestAnObservationKeepsOnePageDiscussion"},
	"R9":  {"TestADashboardChatReusesThePersonsLatestChatThereAndRefusesAnotherSubject"},
	"R10": {"TestAChatHoldsOneQueuedFollowUpThatStartsWhenTheRunningTurnEnds"},
	"R11": {"TestRetryAndRerunKeepTheChatModelAndEffortOfTheRequestTheyRepeat", "internal/revisions/control_test.go:TestAnInvestigationConcludesContinuesAndResumesOnlyAfterTheRightFailure", "internal/revisions/fences_test.go:TestARunTakesOneSuccessorWhetherItWasRetriedOrContinued"},
	"R12": {"TestABuiltInRevisionEndsInAProposal"},
	"R13": {"TestTheClaimProtocolFencesRunsAndKeepsTheBuiltInAgentOffExternalRuns", "internal/agent/tools/claims_ext_test.go:TestAServiceAccountClaimsReportsAndFinishesItsRun"},
	"R14": {"TestASavedAgentRefusesAWakeItsBrakesForbidAndListsEveryWake", "internal/studio/triggers_test.go:TestAWakeFollowsTheBrakesInOrder", "internal/studio/triggers_test.go:TestARefusedWakeIsRecordedToldAndRateLimited", "internal/studio/triggers_test.go:TestAnEventCauseDropsSelfTriggersAndCarriesTheHop"},
	"R15": {"TestASavedAgentStopsWakingOnceItsMonthlyBudgetIsSpent", "internal/runsession/rules_test.go:TestTheCostLimitPricesTheModelOrFallsBackToTheReportedCost", "internal/revisions/lists_test.go:TestTheDailyRunLimitStopsTheRunPastItWithAPlainReason", "internal/studio/budget_test.go:TestSpentThisMonthCountsFinishedAndRunningRunsAndNeverAnUnpricedOneAsZero", "internal/llm/pricing/pricing_test.go:TestAModelWithoutACompletePriceIsNeverPricedAsZero"},
	"R16": {"TestTheInboxExplainsEachItemAndKeepsReadAndDoneState", "TestTheFixtureAnswersAsRecorded"},
	"R17": {"TestAuditActionsOfConversationsStillRecordAndFilter"},
	"R18": {"internal/db/isolation_test.go:TestEveryTableIsInAWorkspaceOrListed", "internal/public/workspace_test.go:TestAPublicLinkUnderAWorkspacePathIsFoundOnlyInThatWorkspace"},
	"R19": {"TestMessageTextFollowsTheSharedTextRules"},
	"R20": {"TestEvidencePinsAreReadOnlyByTheChatsOwnerAndAdmins", "internal/pins/pins_test.go:TestAPinNamesOneTargetItWasAddedAs"},
	"R21": {"TestOpenPagesReceiveLiveUpdatesOfThreadsAndChats"},
	"R22": {"TestAPublicLinkOpensItsDashboardWithoutSignInUntilRevoked", "internal/public/rca_test.go:TestAnRCALinkServesTheStoredRevisionAndItsSnapshots"},
	"R23": {"TestEveryRecordedMCPToolStillAnswersForSomeCredential"},
	"R24": {"TestTheFixtureAnswersAsRecorded"},
}

func TestEveryContractRowIsPinnedByATestThatExists(t *testing.T) {
	_, here, _, _ := runtime.Caller(0)
	dir := filepath.Dir(here)
	root := filepath.Join(dir, "..", "..", "..")
	defined := map[string]map[string]bool{}
	testsIn := func(path string) map[string]bool {
		if names, ok := defined[path]; ok {
			return names
		}
		names := map[string]bool{}
		files, _ := filepath.Glob(path)
		for _, f := range files {
			parsed, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			for _, decl := range parsed.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil {
					names[fn.Name.Name] = true
				}
			}
		}
		defined[path] = names
		return names
	}
	for i := 1; i <= 24; i++ {
		row := "R" + itoa(i)
		tests := pinnedBy[row]
		if len(tests) == 0 {
			t.Errorf("%s names no test", row)
		}
		for _, name := range tests {
			path := filepath.Join(dir, "*_test.go")
			if file, fn, elsewhere := strings.Cut(name, ":"); elsewhere {
				path, name = filepath.Join(root, file), fn
			}
			if !testsIn(path)[name] {
				t.Errorf("%s names %s, which is not a test in %s", row, name, path)
			}
		}
	}
	if len(pinnedBy) != 24 {
		t.Errorf("the contract has 24 rows, the index names %d", len(pinnedBy))
	}
}
