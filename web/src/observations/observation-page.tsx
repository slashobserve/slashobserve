import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"

import { loadProblemText } from "@/api/errors"
import { opensByDefault } from "@/components/dock/card-width"
import { LoadProblem } from "@/components/load-problem"
import { Button, buttonVariants } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { useDocumentTitle } from "@/lib/document-title"
import { observationsLink } from "@/lib/links"
import { cn } from "@/lib/utils"
import { RcaPanel } from "@/rca/rca-panel"
import { rcasQuery } from "@/rca/queries"

import { AddBlockRow } from "./add-block-row"
import {
  BlockEditorContext,
  BlockEditorDock,
  type BlockEditRequest,
  type ReplaceGuard,
} from "./block-editor"
import { BlockList, type Reveal } from "./block-list"
import {
  BlockInspectContext,
  BlockInspectDock,
  useBlockInspectState,
} from "./blocks/block-inspect"
import { PageRangeContext } from "./blocks/block-data"
import { observationIsMissing } from "./errors"
import { MovePanel } from "./move-panel"
import { ObservationDiscussion } from "./observation-discussion"
import { ObservationHeader, ObservationTitle } from "./observation-header"
import { ObservationPanel } from "./observation-panel"
import {
  useObservation,
  useObservationLive,
  type ObservationEnvelope,
} from "./queries"
import { plainTitle } from "@/comments/plain-title"

const columnClass = "flex w-full flex-col gap-8"

function ObservationSkeleton() {
  return (
    <div aria-busy="true" className={columnClass}>
      <Skeleton className="h-7 w-1/2" />
      <div className="flex flex-col gap-6">
        {[0, 1, 2].map((row) => (
          <Skeleton key={row} className="h-40 rounded-card" />
        ))}
      </div>
    </div>
  )
}

function ObservationNotFound() {
  return (
    <div className="flex min-h-full flex-col items-center justify-center gap-4 text-center">
      <h1 className="text-2xl font-semibold">Observation not found</h1>
      <p className="text-sm text-muted-foreground">
        This observation does not exist or you cannot see it
      </p>
      <Link
        {...observationsLink()}
        className={cn(buttonVariants({ variant: "outline" }))}
      >
        Back to Observations
      </Link>
    </div>
  )
}

type RcaControl = { open: boolean; onOpenChange: (open: boolean) => void }

function LoadedObservation({
  envelope,
  rca,
  focusedThreadId,
}: {
  envelope: ObservationEnvelope
  rca: RcaControl
  focusedThreadId?: string | undefined
}) {
  const { observation, permissions } = envelope
  const blocks = observation.blocks ?? []
  const canAdd = permissions.edit || permissions.comment
  const canPublish = observation.allowed_actions.includes("publish")
  const isPrivate = envelope.folder.personal
  const mustMoveToPublish =
    isPrivate && observation.allowed_actions.includes("move")
  const revisions = useQuery(rcasQuery(observation.id))
  const hasRevisions = (revisions.data?.length ?? 0) > 0
  const rcaButton = useRef<HTMLButtonElement>(null)
  const [panelShown, setPanelShown] = useState(() =>
    opensByDefault(window.innerWidth)
  )
  const [moving, setMoving] = useState(false)
  const [picking, setPicking] = useState(false)
  const [editing, setEditing] = useState<BlockEditRequest | null>(null)
  const [editorKey, setEditorKey] = useState(0)
  const replaceGuard = useRef<ReplaceGuard | null>(null)
  const [reveal, setReveal] = useState<Reveal | null>(null)
  const [footerSlot, setFooterSlot] = useState<HTMLDivElement | null>(null)
  const toggleRef = useRef<HTMLButtonElement>(null)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const moreButton = useRef<HTMLButtonElement>(null)
  const focusAfterToggle = useRef<"toggle" | "heading" | null>(null)
  useObservationLive(observation)
  const inspect = useBlockInspectState(blocks)
  const pageRange = useMemo(
    () => ({ from: observation.from, to: observation.to }),
    [observation.from, observation.to]
  )
  const inspecting = inspect.block !== undefined
  const replaceEditor = useCallback((replace: () => void) => {
    if (replaceGuard.current === null) replace()
    else replaceGuard.current(replace)
  }, [])
  const blockEditor = useMemo(
    () => ({
      open: (request: BlockEditRequest) => {
        if (
          request.kind === "edit" &&
          editing?.kind === "edit" &&
          editing.blockId === request.blockId
        ) {
          return
        }
        replaceEditor(() => {
          setPicking(false)
          setEditing(request)
          setEditorKey((key) => key + 1)
        })
      },
      canSuggest: permissions.comment,
    }),
    [permissions.comment, editing, replaceEditor]
  )
  const closeEditor = useCallback(() => setEditing(null), [])
  const closeInspect = inspect.close
  const setRcaOpen = rca.onOpenChange
  const savedFromEditor = useCallback(
    (blockId: string) => {
      setEditing(null)
      closeInspect()
      setPanelShown(true)
      setReveal({ id: blockId, focus: true })
    },
    [closeInspect]
  )

  useEffect(() => {
    const target = focusAfterToggle.current
    focusAfterToggle.current = null
    if (target === "toggle") toggleRef.current?.focus()
    if (target === "heading") headingRef.current?.focus()
  }, [panelShown])

  const revealed = useCallback(() => setReveal(null), [])
  const added = useCallback(
    (blockId: string) => setReveal({ id: blockId, focus: true }),
    []
  )
  const showBlock = useCallback(
    (blockId: string, focus: boolean) =>
      replaceEditor(() => {
        setEditing(null)
        setPicking(false)
        setMoving(false)
        closeInspect()
        setRcaOpen(false)
        setPanelShown(true)
        setReveal({ id: blockId, focus })
      }),
    [replaceEditor, closeInspect, setRcaOpen]
  )
  const onShowBlock = useCallback(
    (blockId: string) => showBlock(blockId, true),
    [showBlock]
  )
  const addedFromDiscussion = useCallback(
    (blockId: string) => showBlock(blockId, false),
    [showBlock]
  )

  function onToggle() {
    if (panelShown) {
      setPanelShown(false)
      return
    }
    focusAfterToggle.current = "heading"
    setPanelShown(true)
  }

  function onClosePane() {
    focusAfterToggle.current = "toggle"
    setPanelShown(false)
  }

  return (
    <>
      <ObservationHeader
        envelope={envelope}
        panel={{ shown: panelShown, onToggle, toggleRef }}
        onMove={() => setMoving(true)}
        moreButtonRef={moreButton}
        extraActions={
          canPublish || mustMoveToPublish || hasRevisions ? (
            <Button
              ref={rcaButton}
              variant="outline"
              size="sm"
              onClick={() => rca.onOpenChange(true)}
            >
              {canPublish || mustMoveToPublish
                ? "Publish as RCA"
                : "RCA revisions"}
            </Button>
          ) : null
        }
      />
      <ObservationDiscussion
        observation={observation}
        folderTitle={envelope.folder.title}
        canAdd={canAdd}
        canEdit={permissions.edit}
        focusedThreadId={focusedThreadId}
        onShowBlock={onShowBlock}
        onAdded={addedFromDiscussion}
      />
      {panelShown ? (
        <ObservationPanel
          hidden={
            rca.open || moving || picking || inspecting || editing !== null
          }
          headingRef={headingRef}
          onClose={onClosePane}
        >
          <ObservationTitle envelope={envelope} />
          <BlockEditorContext value={canAdd ? blockEditor : null}>
            <PageRangeContext value={pageRange}>
              <BlockInspectContext value={inspect.context}>
                <BlockList
                  observation={observation}
                  blocks={blocks}
                  canAdd={canAdd}
                  canComment={permissions.comment}
                  reveal={reveal}
                  onRevealed={revealed}
                  onAdded={added}
                  footerSlot={footerSlot}
                />
              </BlockInspectContext>
            </PageRangeContext>
            {canAdd ? (
              <AddBlockRow
                observation={observation}
                blocks={blocks}
                canEdit={permissions.edit}
                picking={picking}
                onPickingChange={(next) => {
                  if (!next) setPicking(false)
                  else {
                    replaceEditor(() => {
                      setEditing(null)
                      setPicking(true)
                    })
                  }
                }}
                onAdded={added}
              />
            ) : null}
          </BlockEditorContext>
          <div ref={setFooterSlot} className="contents" />
        </ObservationPanel>
      ) : null}
      {editing !== null ? (
        <PageRangeContext value={pageRange}>
          <BlockEditorDock
            key={editorKey}
            hidden={rca.open || moving}
            observation={observation}
            blocks={blocks}
            request={editing}
            canEdit={permissions.edit}
            onClose={closeEditor}
            onSaved={savedFromEditor}
            replaceGuardRef={replaceGuard}
          />
        </PageRangeContext>
      ) : null}
      {inspect.block !== undefined &&
      !(rca.open || moving || picking || editing !== null) ? (
        <BlockInspectDock
          block={inspect.block}
          tab={inspect.tab}
          target={inspect.target}
          onTabChange={inspect.setTab}
          onClose={inspect.close}
        />
      ) : null}
      {rca.open ? (
        <RcaPanel
          observation={observation}
          trigger={rcaButton}
          blocks={blocks}
          onShowBlock={onShowBlock}
          onClose={() => rca.onOpenChange(false)}
          personal={isPrivate}
          {...(mustMoveToPublish
            ? {
                privateFolder: () => {
                  rca.onOpenChange(false)
                  setMoving(true)
                },
              }
            : {})}
        />
      ) : null}
      {moving ? (
        <MovePanel
          observation={observation}
          confined={envelope.confined}
          trigger={moreButton}
          onClose={() => setMoving(false)}
        />
      ) : null}
    </>
  )
}

export function ObservationPage({
  observationId,
  rca,
  focusedThreadId,
}: {
  observationId: string
  rca: RcaControl
  focusedThreadId?: string | undefined
}) {
  const query = useObservation(observationId)
  const title =
    query.data === undefined
      ? undefined
      : plainTitle(query.data.observation.title)
  useDocumentTitle(
    title === undefined
      ? "Observation - SlashObserve"
      : `${title} - Observations - SlashObserve`
  )
  if (query.data !== undefined)
    return (
      <LoadedObservation
        envelope={query.data}
        rca={rca}
        focusedThreadId={focusedThreadId}
      />
    )
  if (observationIsMissing(query.error)) {
    return <ObservationNotFound />
  }
  if (query.isError) {
    return (
      <div className={columnClass}>
        <LoadProblem
          title="Could not load this observation"
          detail={loadProblemText(query.error)}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      </div>
    )
  }
  return <ObservationSkeleton />
}
