import {
  useEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
} from "react"
import { useNavigate } from "@tanstack/react-router"
import {
  LinkIcon,
  MoreHorizontalIcon,
  PanelRightIcon,
  Trash2Icon,
} from "lucide-react"
import { toast } from "sonner"

import { problemText } from "@/api/errors"
import { AuthorMark } from "@/components/author-mark"
import { DockToggle } from "@/components/dock/dock-toggle"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { markOf } from "@/lib/author"
import { dashboardLink, observationPath } from "@/lib/links"
import { appUrl } from "@/lib/workspace-base"
import { cn } from "@/lib/utils"
import { TopRowActions } from "@/shell/top-row-actions"

import { DeleteObservationsDialog } from "./delete-dialog"
import { blockWriteProblem } from "./errors"
import {
  useMakeDashboard,
  usePinObservation,
  useUpdateObservation,
  type Observation,
  type ObservationEnvelope,
} from "./queries"
import { PageRangeControl } from "./page-range-control"
import { StateControl } from "./state-control"
import { plainTitle } from "@/comments/plain-title"
import { keptTitleNote } from "@/chat/shared-title"

const titleType = "text-[28px] leading-9 font-semibold tracking-[-0.01em]"

type Props = {
  envelope: ObservationEnvelope
  panel: {
    shown: boolean
    onToggle: () => void
    toggleRef: RefObject<HTMLButtonElement | null>
  }
  onMove: () => void
  moreButtonRef: RefObject<HTMLButtonElement | null>
  extraActions?: ReactNode
}

function EditableTitle({ observation }: { observation: Observation }) {
  const canEdit = observation.allowed_actions.includes("update")
  const update = useUpdateObservation(observation.id)
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState(observation.title)
  const [problem, setProblem] = useState<string | null>(null)
  const settled = useRef(false)
  const returnFocus = useRef(false)
  const titleButton = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    if (!editing && returnFocus.current) {
      returnFocus.current = false
      titleButton.current?.focus()
    }
  }, [editing])

  function begin() {
    settled.current = false
    setDraft(observation.title)
    setProblem(null)
    setEditing(true)
  }

  function leave(focus: boolean) {
    settled.current = true
    returnFocus.current = focus
    setProblem(null)
    setEditing(false)
  }

  function commit(focus: boolean) {
    if (settled.current || update.isPending) return
    const next = draft.trim()
    if (next === "" || next === observation.title) {
      leave(focus)
      return
    }
    update.mutate(
      { title: next },
      {
        onSuccess: (envelope) => {
          leave(focus)
          const note = keptTitleNote(
            "observation",
            envelope.observation.chat_rename
          )
          if (note !== null) toast.info(note)
        },
        onError: (error) => setProblem(blockWriteProblem(error).text),
      }
    )
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === "Enter") {
      event.preventDefault()
      commit(true)
    } else if (event.key === "Escape") {
      event.preventDefault()
      event.stopPropagation()
      leave(true)
    }
  }

  if (!canEdit)
    return <h1 className={titleType}>{plainTitle(observation.title)}</h1>

  if (editing) {
    return (
      <div className="flex flex-col gap-1">
        <h1 className="contents">
          <Input
            aria-label="Title"
            autoFocus
            maxLength={200}
            value={draft}
            readOnly={update.isPending}
            aria-invalid={problem !== null}
            className={cn(titleType, "h-11 md:text-[28px] narrow:text-[28px]")}
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={onKeyDown}
            onBlur={() => commit(false)}
          />
        </h1>
        {problem === null ? null : (
          <p role="alert" className="text-sm text-destructive">
            {problem}
          </p>
        )}
      </div>
    )
  }

  return (
    <h1 className={titleType}>
      <button
        ref={titleButton}
        type="button"
        className="-mx-2 w-[calc(100%+1rem)] rounded-control px-2 text-left outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
        onClick={begin}
      >
        {plainTitle(observation.title)}
      </button>
    </h1>
  )
}

async function copyLink(id: string) {
  try {
    await navigator.clipboard.writeText(appUrl(observationPath(id)))
    toast.success("Link copied")
  } catch {
    toast.error("Could not copy the link")
  }
}

export function ObservationHeader({
  envelope,
  panel: { shown, onToggle, toggleRef },
  onMove,
  moreButtonRef,
  extraActions,
}: Props) {
  const { observation } = envelope
  const canMove = observation.allowed_actions.includes("move")
  const canDelete = observation.allowed_actions.includes("delete")
  const canPin = observation.can_pin
  const canMake = (observation.blocks ?? []).some(
    (block) => block.kind === "panel" && block.state === "live"
  )
  const [deleting, setDeleting] = useState(false)
  const navigate = useNavigate()
  const pin = usePinObservation(observation.id)
  const make = useMakeDashboard({ observationId: observation.id })
  const pinned = observation.pinned || pin.isSuccess

  return (
    <>
      <TopRowActions>
        <AuthorMark mark={markOf(observation.created_by)} size={24} />
        <PageRangeControl observation={observation} />
        {extraActions}
        <Button
          variant="outline"
          size="sm"
          onClick={() => void copyLink(observation.id)}
        >
          <LinkIcon aria-hidden="true" />
          Share
        </Button>
        <DockToggle
          ref={toggleRef}
          icon={PanelRightIcon}
          label="Observation"
          count={0}
          pressed={shown}
          onToggle={onToggle}
        />
        {canMove || canDelete || canPin || canMake ? (
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  ref={moreButtonRef}
                  size="icon-sm"
                  aria-label="More actions"
                />
              }
            >
              <MoreHorizontalIcon aria-hidden="true" />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="min-w-max">
              {canPin ? (
                <DropdownMenuItem
                  disabled={pinned || pin.isPending}
                  onClick={() =>
                    pin.mutate(undefined, {
                      onSuccess: () => toast.success("Pinned to the dashboard"),
                      onError: (error) => toast.error(problemText(error)),
                    })
                  }
                >
                  {pinned ? "Pinned to dashboard" : "Pin to dashboard"}
                </DropdownMenuItem>
              ) : null}
              {canMake ? (
                <DropdownMenuItem
                  disabled={make.isPending}
                  onClick={() =>
                    make.mutate(undefined, {
                      onSuccess: (saved) =>
                        void navigate(
                          dashboardLink(
                            saved.dashboard.id,
                            saved.dashboard.title
                          )
                        ),
                      onError: (error) => toast.error(problemText(error)),
                    })
                  }
                >
                  Make a dashboard
                </DropdownMenuItem>
              ) : null}
              {canMove ? (
                <DropdownMenuItem onClick={onMove}>
                  Move to folder
                </DropdownMenuItem>
              ) : null}
              {canDelete ? (
                <DropdownMenuItem
                  variant="destructive"
                  onClick={() => setDeleting(true)}
                >
                  <Trash2Icon aria-hidden="true" />
                  Delete observation
                </DropdownMenuItem>
              ) : null}
            </DropdownMenuContent>
          </DropdownMenu>
        ) : null}
      </TopRowActions>
      <DeleteObservationsDialog
        targets={[{ id: observation.id, title: observation.title }]}
        open={deleting}
        onOpenChange={setDeleting}
        onDeleted={() => void navigate({ to: "/observations" })}
      />
    </>
  )
}

export function ObservationTitle({
  envelope,
}: {
  envelope: ObservationEnvelope
}) {
  return (
    <div className="flex flex-col gap-3">
      <EditableTitle observation={envelope.observation} />
      <StateControl
        observation={envelope.observation}
        folder={envelope.folder}
      />
    </div>
  )
}
