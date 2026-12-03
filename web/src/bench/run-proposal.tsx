import { useId, useMemo, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link, useRouteContext } from "@tanstack/react-router"
import { toast } from "sonner"

import { loadProblemText, problemText } from "@/api/errors"
import { StatusLabel } from "@/components/status-label"
import { Button, buttonVariants } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { dashboardVersionQuery } from "@/dashboards/queries"
import { groupChanges, panelTitles } from "@/history/diff-groups"
import { DiffGroupList } from "@/history/version-diff"
import { dashboardLink, proposalLink } from "@/lib/links"
import { cn } from "@/lib/utils"
import { mergeProblems } from "@/proposals/merge-problem"
import {
  proposalQuery,
  useDiscardProposal,
  useMergeProposal,
  type Proposal,
} from "@/proposals/queries"

import {
  applyHint,
  applyLabel,
  changeWords,
  panelCountTexts,
  panelName,
  proposalView,
  removalText,
  versionStepText,
} from "./proposal-model"

function PanelChanges({ proposal }: { proposal: Proposal }) {
  if (proposal.panel_changes.length === 0) return null
  return (
    <ul
      aria-label="Panel changes"
      className="flex flex-col divide-y rounded-control border text-[13px]"
    >
      {proposal.panel_changes.map((change) => (
        <li
          key={change.id}
          className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5 px-2.5 py-1.5"
        >
          <span className="min-w-0 wrap-anywhere">
            <span className={cn(change.change === "removed" && "line-through")}>
              {panelName(change)}
            </span>
            {change.fields.length > 0 ? (
              <span className="text-muted-foreground">
                {" "}
                · {change.fields.join(", ")}
              </span>
            ) : null}
          </span>
          <span className="text-xs text-muted-foreground">
            {changeWords[change.change]}
          </span>
        </li>
      ))}
    </ul>
  )
}

function Removals({ proposal }: { proposal: Proposal }) {
  const removed = proposal.panel_changes.filter(
    (change) => change.change === "removed"
  )
  if (removed.length === 0) return null
  return (
    <div className="flex flex-col gap-0.5 text-[13px]">
      {removed.map((change) => (
        <p key={change.id}>{removalText(change, proposal.base_version)}</p>
      ))}
    </div>
  )
}

const tabClass =
  "h-auto flex-none rounded-none border-0 border-b-2 border-transparent px-0 pb-1.5 text-[13px] font-medium text-muted-foreground -mb-px after:hidden data-active:border-foreground data-active:text-foreground dark:data-active:border-foreground dark:group-data-[variant=line]/tabs-list:data-active:border-foreground"

function SpecDiff({ proposal }: { proposal: Proposal }) {
  const base = useQuery(
    dashboardVersionQuery(proposal.dashboard_id, proposal.base_version)
  )
  const baseSpec = base.data?.version.spec
  const titles = useMemo(
    () => ({ from: panelTitles(baseSpec), to: panelTitles(proposal.spec) }),
    [baseSpec, proposal.spec]
  )
  const groups = useMemo(
    () => groupChanges(proposal.diff, titles),
    [proposal.diff, titles]
  )
  if (groups.length === 0) {
    return (
      <p className="text-[13px] text-muted-foreground">
        The proposal leaves the Spec of version {proposal.base_version} as it
        is.
      </p>
    )
  }
  return (
    <div className="flex flex-col gap-2">
      <p className="text-xs text-muted-foreground">
        What the proposal changes in the Spec of version {proposal.base_version}
        , field by field, as the server compared them.
      </p>
      {base.isPending ? (
        <Skeleton aria-busy="true" className="h-24 w-full" />
      ) : (
        <DiffGroupList groups={groups} titles={titles} />
      )}
    </div>
  )
}

function ProposalButtons({ proposal }: { proposal: Proposal }) {
  const merge = useMergeProposal(proposal.id)
  const discard = useDiscardProposal(proposal.id)
  const [confirming, setConfirming] = useState(false)
  const [problem, setProblem] = useState<string | null>(null)
  const hintId = useId()
  if (proposal.state !== "open") return null
  const canMerge = proposal.allowed_actions.includes("merge")
  const canDiscard = proposal.allowed_actions.includes("discard")
  const hint = applyHint(proposal)
  const busy = merge.isPending || discard.isPending

  function apply() {
    if (hint !== null || busy) return
    setProblem(null)
    merge.mutate(
      { revision: proposal.revision, choices: [] },
      {
        onSuccess: (merged) =>
          toast.success(
            merged.merged_version === null
              ? "Applied; the dashboard already had this change"
              : `Applied as version ${merged.merged_version}`
          ),
        onError: (error) => setProblem(problemText(error, mergeProblems)),
      }
    )
  }

  function withdraw() {
    setProblem(null)
    discard.mutate("", {
      onSuccess: () => {
        setConfirming(false)
        toast.success("Withdrew the proposal")
      },
      onError: (error) => setProblem(loadProblemText(error)),
    })
  }

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        {canMerge ? (
          <Button
            size="sm"
            aria-disabled={hint !== null || undefined}
            aria-describedby={hint === null ? undefined : hintId}
            aria-busy={merge.isPending || undefined}
            disabled={busy}
            onClick={apply}
          >
            {applyLabel(proposal)}
          </Button>
        ) : null}
        {canDiscard && !confirming ? (
          <Button
            variant="outline"
            size="sm"
            disabled={busy}
            onClick={() => setConfirming(true)}
          >
            Withdraw
          </Button>
        ) : null}
        <Link
          {...proposalLink(proposal.id)}
          className={cn(buttonVariants({ variant: "ghost", size: "sm" }))}
        >
          Open proposal
        </Link>
      </div>
      {confirming ? (
        <div
          role="group"
          aria-label="Withdraw the proposal"
          className="flex flex-wrap items-center gap-2 text-[13px]"
        >
          <span>Withdraw it? Nothing it changes is saved.</span>
          <Button
            variant="destructive"
            size="sm"
            disabled={busy}
            aria-busy={discard.isPending || undefined}
            onClick={withdraw}
          >
            Withdraw
          </Button>
          <Button
            variant="outline"
            size="sm"
            disabled={busy}
            onClick={() => setConfirming(false)}
          >
            Keep it
          </Button>
        </div>
      ) : null}
      {hint === null || !canMerge ? null : (
        <p id={hintId} className="text-xs text-muted-foreground">
          {hint}
        </p>
      )}
      {problem === null ? null : (
        <p role="alert" className="text-xs text-destructive">
          {problem}
        </p>
      )}
    </div>
  )
}

export function RunProposal({
  proposalId,
  dashboardTitle,
}: {
  proposalId: string
  dashboardTitle?: string | undefined
}) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const query = useQuery(proposalQuery(proposalId))
  const proposal = query.data
  if (proposal === undefined) {
    return (
      <p className="text-[13px] text-muted-foreground">
        {query.isError
          ? loadProblemText(query.error)
          : "Loading the proposal..."}
      </p>
    )
  }
  const view = proposalView(proposal, principal.id)
  const counts = panelCountTexts(proposal.panel_counts)
  const step = versionStepText(proposal)
  return (
    <section
      aria-label="Proposal"
      className="flex flex-col gap-2.5 rounded-card border px-3.5 py-3"
    >
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <StatusLabel tone={view.tone}>{view.status}</StatusLabel>
        <span className="text-[13px] text-muted-foreground">
          <Link
            {...dashboardLink(proposal.dashboard_id, dashboardTitle)}
            className="rounded-sm text-foreground underline-offset-3 outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
          >
            {dashboardTitle ?? "The dashboard"}
          </Link>
          {step === null ? null : ` · ${step}`}
        </span>
      </div>
      <Tabs defaultValue="preview">
        <TabsList
          variant="line"
          activateOnFocus
          aria-label="Proposal"
          className="h-auto w-full justify-start gap-[18px] border-b p-0"
        >
          <TabsTrigger value="preview" className={tabClass}>
            Preview
          </TabsTrigger>
          <TabsTrigger value="diff" className={tabClass}>
            Spec diff
          </TabsTrigger>
        </TabsList>
        <TabsContent value="preview" className="flex flex-col gap-2.5 pt-2.5">
          {counts.length === 0 ? (
            <p className="text-[13px] text-muted-foreground">
              No panel changes; only settings or variables change.
            </p>
          ) : (
            <p className="text-[13px] font-medium">{counts.join(" · ")}</p>
          )}
          <PanelChanges proposal={proposal} />
        </TabsContent>
        <TabsContent value="diff" className="pt-2.5">
          <SpecDiff proposal={proposal} />
        </TabsContent>
      </Tabs>
      {proposal.state === "open" ? <Removals proposal={proposal} /> : null}
      {view.note === null ? null : (
        <p className="text-[13px] text-muted-foreground">{view.note}</p>
      )}
      <ProposalButtons proposal={proposal} />
    </section>
  )
}
