import { useId, useMemo, useState } from "react"
import { useQueries, useQuery } from "@tanstack/react-query"

import { RequestCommentAccess } from "@/access/request-comment-access"
import { EntryAction } from "@/activity/entry-frame"
import { ShowFilter } from "@/activity/show-filter"
import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import { observationKeys } from "@/api/keys"
import { useDatasources } from "@/datasources/queries"
import {
  BlockSelect,
  DiscussionFeed,
  DiscussionParticipants,
} from "@/discussion/discussion"
import { noFilter, type DiscussionFilter } from "@/discussion/discussion-filter"
import type { DiscussionShow } from "@/discussion/discussion-model"

import { snapshotIdOf, snapshotQuery } from "./blocks/block-data"
import {
  blockSubject,
  changeEventTypes,
  observationChanges,
} from "./discussion-changes"
import { AddToPage } from "./add-to-page"
import type { Block, Observation } from "./queries"
import { actorText } from "@/lib/author"

const showOptions: { value: DiscussionShow; label: string }[] = [
  { value: "everything", label: "Everything" },
  { value: "messages", label: "Messages only" },
  { value: "changes", label: "Changes only" },
]

const changeEventLimit = 100
const changeEventPages = 5

type Props = {
  observation: Observation
  folderTitle: string
  canAdd: boolean
  canEdit: boolean
  focusedThreadId?: string | undefined
  onShowBlock: (blockId: string) => void
  onAdded: (blockId: string) => void
}

type FrozenPanel = { id: string; panel: { [key: string]: unknown } }

function snapshotTitlesOf(
  results: readonly { data?: FrozenPanel | undefined }[]
): ReadonlyMap<string, string> {
  const titles = new Map<string, string>()
  for (const { data } of results) {
    const title = data?.panel.title
    if (
      data !== undefined &&
      typeof title === "string" &&
      title.trim() !== ""
    ) {
      titles.set(data.id, title)
    }
  }
  return titles
}

function useSnapshotTitles(blocks: readonly Block[]) {
  const ids = blocks.flatMap((block) => snapshotIdOf(block) ?? [])
  return useQueries({
    queries: ids.map(snapshotQuery),
    combine: snapshotTitlesOf,
  })
}

function useChangeEvents(observation: Observation) {
  return useQuery({
    queryKey: observationKeys.changes(observation.id, observation.updated_at),
    queryFn: async ({ signal }) => {
      const events = []
      let cursor: string | undefined
      for (let page = 0; page < changeEventPages; page++) {
        const body = await api
          .GET("/activity", {
            params: {
              query: {
                observation_id: observation.id,
                type: [...changeEventTypes],
                limit: changeEventLimit,
                ...(cursor === undefined ? {} : { cursor }),
              },
            },
            signal,
          })
          .then(unwrap)
        events.push(...body.activity)
        if (body.next_cursor === null) break
        cursor = body.next_cursor
      }
      return events
    },
    placeholderData: (previous) => previous,
    staleTime: Infinity,
  })
}

export function ObservationDiscussion({
  observation,
  folderTitle,
  canAdd,
  canEdit,
  focusedThreadId,
  onShowBlock,
  onAdded,
}: Props) {
  const datasources = useDatasources()
  const events = useChangeEvents(observation)
  const snapshotTitles = useSnapshotTitles(observation.blocks ?? [])
  const entries = useMemo(
    () =>
      observationChanges(observation, {
        folderTitle,
        datasources: datasources.data ?? [],
        events: events.data ?? [],
        snapshotTitles,
      }),
    [observation, folderTitle, datasources.data, events.data, snapshotTitles]
  )
  const blocks = useMemo(
    () =>
      (observation.blocks ?? [])
        .toSorted((a, b) => a.position - b.position)
        .map((block) => ({
          id: block.id,
          title: blockSubject(block, snapshotTitles),
        })),
    [observation.blocks, snapshotTitles]
  )
  const [show, setShow] = useState<DiscussionShow>("everything")
  const [filterBlock, setFilterBlock] = useState<string | null>(null)
  const [anchor, setAnchor] = useState<string | null>(null)
  const blockFilterId = useId()
  const filter: DiscussionFilter = {
    show,
    blockId: blocks.some((block) => block.id === filterBlock)
      ? filterBlock
      : null,
  }

  function chooseFilterBlock(blockId: string | null) {
    setFilterBlock(blockId)
    if (blockId !== null) setAnchor(blockId)
  }

  function clearFilter() {
    setShow(noFilter.show)
    setFilterBlock(noFilter.blockId)
  }

  const [filteredFor, setFilteredFor] = useState(focusedThreadId)
  if (filteredFor !== focusedThreadId) {
    setFilteredFor(focusedThreadId)
    if (focusedThreadId !== undefined) clearFilter()
  }

  return (
    <section
      aria-label="Discussion"
      className="mx-auto flex w-full max-w-[820px] flex-col"
    >
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1.5 py-2">
        <ShowFilter options={showOptions} value={show} onChange={setShow} />
        <label
          htmlFor={blockFilterId}
          className="text-xs text-muted-foreground"
        >
          Block
        </label>
        <BlockSelect
          id={blockFilterId}
          label="Block"
          noneLabel="All blocks"
          blocks={blocks}
          value={filter.blockId}
          onChange={chooseFilterBlock}
          className="max-w-44 min-w-0"
        />
        <span className="ml-auto">
          <DiscussionParticipants target={`observation:${observation.id}`} />
        </span>
      </div>
      <DiscussionFeed
        page
        target={`observation:${observation.id}`}
        hint="Everyone on this observation sees it"
        emptyText="No messages yet. Ask a question or leave a note."
        changes={{ entries, onSelect: onShowBlock }}
        blocks={{
          items: blocks,
          anchor,
          onAnchorChange: setAnchor,
          onShow: onShowBlock,
        }}
        view={{ filter, onClear: clearFilter }}
        {...(focusedThreadId === undefined ? {} : { focusedThreadId })}
        readOnlyAction={
          <RequestCommentAccess
            object={{ kind: "observation", id: observation.id }}
          />
        }
        messageActions={(message, { reply }) =>
          reply === null && !canAdd ? undefined : (
            <>
              {reply === null ? null : (
                <EntryAction
                  icon={null}
                  aria-label={`Reply to ${actorText(message.actor)}`}
                  onClick={reply}
                >
                  Reply
                </EntryAction>
              )}
              {canAdd ? (
                <AddToPage
                  observationId={observation.id}
                  message={message}
                  canEdit={canEdit}
                  onAdded={onAdded}
                />
              ) : null}
            </>
          )
        }
      />
    </section>
  )
}
