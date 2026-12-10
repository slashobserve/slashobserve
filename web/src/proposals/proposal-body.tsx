import { useMemo } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"

import { AuthorMark } from "@/components/author-mark"
import { BylineName } from "@/components/byline-name"
import { RelativeTime } from "@/components/relative-time"
import {
  dashboardVersionQuery,
  latestDashboardQuery,
} from "@/dashboards/queries"
import { groupChanges, panelTitles } from "@/history/diff-groups"
import { DiffGroupList } from "@/history/version-diff"
import { Skeleton } from "@/components/ui/skeleton"
import { actingLine, markOf } from "@/lib/author"
import { dashboardLink, proposalPreviewLink } from "@/lib/links"

import { ConflictChoices, type Side } from "./conflict-choices"
import {
  changeRows,
  dashboardLinkOf,
  previewLinkText,
  stateLine,
  type ChangeRow,
  type Picks,
} from "./proposal-view"
import type { Proposal } from "./queries"

type Props = {
  proposal: Proposal
  picks: Picks
  onPick: (key: string, side: Side) => void
  disabled?: boolean
  headingLevel?: 1 | 2
}

function Row({
  row,
  picks,
  onPick,
  disabled,
}: {
  row: ChangeRow
  picks: Picks
  onPick: Props["onPick"]
  disabled: boolean
}) {
  return (
    <li className="flex flex-col gap-2 py-3">
      <div className="flex items-center gap-2">
        <span className="text-13 font-semibold wrap-anywhere">{row.label}</span>
        <span className="rounded-control bg-muted px-2 py-0.5 text-xs">
          {row.change}
        </span>
      </div>
      {row.conflict === null ? null : (
        <ConflictChoices
          conflict={row.conflict}
          label={row.label}
          dashboardTitle={row.dashboardTitle}
          proposalTitle={row.proposalTitle}
          value={picks[row.key]}
          disabled={disabled}
          onChange={(side) => onPick(row.key, side)}
        />
      )}
    </li>
  )
}

export function ProposalBody({
  proposal,
  picks,
  onPick,
  disabled = false,
  headingLevel = 1,
}: Props) {
  const Heading = headingLevel === 1 ? "h1" : "h2"
  const SectionHeading = headingLevel === 1 ? "h2" : "h3"
  const queryClient = useQueryClient()
  const latest = useQuery(
    latestDashboardQuery(queryClient, proposal.dashboard_id)
  )
  const latestSpec = latest.data?.version.spec
  const rows = useMemo(
    () => changeRows(proposal, panelTitles(latestSpec)),
    [proposal, latestSpec]
  )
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
  const { actor } = proposal
  const link = dashboardLinkOf(proposal)
  const preview = previewLinkText(proposal)
  return (
    <div className="flex flex-col gap-4">
      <Heading className="text-xl font-semibold wrap-anywhere">
        {proposal.title}
      </Heading>
      <div className="flex flex-col gap-1.5">
        <div className="flex items-center gap-2 text-13">
          <AuthorMark mark={markOf(actor)} size={24} />
          <BylineName
            name={actor.label}
            acting={actingLine(actor)}
            className="font-medium"
          />
          <span className="text-muted-foreground">
            <RelativeTime iso={proposal.created_at} />
          </span>
        </div>
        <p className="text-13 text-muted-foreground">{stateLine(proposal)}</p>
        {proposal.close_reason === null ? null : (
          <p className="text-13 wrap-anywhere">
            Reason: {proposal.close_reason}
          </p>
        )}
      </div>
      {proposal.summary === "" ? null : (
        <p className="text-sm wrap-anywhere">{proposal.summary}</p>
      )}
      <section className="flex flex-col gap-1">
        <SectionHeading className="text-13 font-medium">Changes</SectionHeading>
        {rows.length === 0 ? (
          <p className="text-13 text-muted-foreground">
            This proposal changes nothing on the current dashboard.
          </p>
        ) : (
          <ul className="divide-y divide-border">
            {rows.map((row) => (
              <Row
                key={row.key}
                row={row}
                picks={picks}
                onPick={onPick}
                disabled={disabled}
              />
            ))}
          </ul>
        )}
      </section>
      {groups.length === 0 ? null : (
        <section className="flex flex-col gap-2">
          <SectionHeading className="text-13 font-medium">
            What changes from version {proposal.base_version}
          </SectionHeading>
          {base.isPending ? (
            <Skeleton aria-busy="true" className="h-24 w-full" />
          ) : (
            <DiffGroupList groups={groups} titles={titles} />
          )}
        </section>
      )}
      <div className="flex flex-wrap gap-x-4 gap-y-1">
        {preview === null ? null : (
          <Link
            {...proposalPreviewLink(proposal.id)}
            className="w-fit text-13 underline underline-offset-4"
          >
            {preview}
          </Link>
        )}
        <Link
          {...dashboardLink(proposal.dashboard_id)}
          search={link.version === null ? {} : { version: link.version }}
          className="w-fit text-13 underline underline-offset-4"
        >
          {link.label}
        </Link>
      </div>
    </div>
  )
}
