import { useId, type ReactNode } from "react"
import {
  ArrowUpIcon,
  ChevronDownIcon,
  CpuIcon,
  LockIcon,
  MessageSquareIcon,
  UsersIcon,
} from "lucide-react"

import { AgentMark } from "@/components/agent-mark"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import { cn } from "@/lib/utils"
import { effortName } from "@/settings/format"

import {
  kindUnavailableText,
  runKindLabels,
  runKinds,
  type RunKind,
} from "./composer-kind"
import { EffortSlider } from "./effort-slider"
import { choiceText, providerGroups, useModelChoice } from "./model-choice"

export const composerFrameClass =
  "flex w-full flex-col rounded-card border border-input bg-background focus-within:ring-2 focus-within:ring-ring has-aria-invalid:border-destructive has-aria-invalid:ring-2 has-aria-invalid:ring-destructive/20 has-aria-invalid:focus-within:ring-destructive"

export const composerTextareaClass =
  "relative block field-sizing-content w-full min-w-0 resize-none border-0 bg-transparent outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed disabled:opacity-60"

export const composerFullTextClass =
  "[scrollbar-gutter:stable] px-4 pt-2.5 pb-1.5 text-[15px] leading-[1.5] narrow:text-base"

export const composerLineTextClass =
  "[scrollbar-gutter:stable] px-1.5 py-1.5 text-sm leading-5 narrow:py-2.5 narrow:text-base narrow:leading-6"

export const composerCommentTextClass =
  "[scrollbar-gutter:stable] min-h-11 px-3 pt-2 pb-1 text-sm leading-5 narrow:text-base narrow:leading-6"

export const composerRoundButtonClass = "size-8 rounded-full narrow:size-11"

export const composerMentionClass = "size-8 narrow:size-11"

export const composerChipSelectClass = "h-6 py-0 text-xs"

export function ComposerSendButton({
  label,
  empty,
  disabled,
  busy,
}: {
  label: string
  empty: boolean
  disabled: boolean
  busy: boolean
}) {
  return (
    <Button
      type="submit"
      variant={empty ? "secondary" : "default"}
      size="icon"
      aria-label={label}
      title={label}
      disabled={disabled}
      focusableWhenDisabled
      aria-busy={busy || undefined}
      className={composerRoundButtonClass}
    >
      <ArrowUpIcon aria-hidden="true" className="size-4 narrow:size-[18px]" />
    </Button>
  )
}

function RunKindItem({
  value,
  label,
  unavailable,
}: {
  value: RunKind
  label: string
  unavailable: string | undefined
}) {
  const reasonId = useId()
  if (unavailable === undefined) {
    return <SelectItem value={value}>{label}</SelectItem>
  }
  return (
    <>
      <Tooltip>
        <TooltipTrigger
          render={
            <SelectItem
              value={value}
              disabled
              aria-describedby={reasonId}
              className="data-disabled:pointer-events-auto"
            />
          }
        >
          {label}
        </TooltipTrigger>
        <TooltipContent side="right">{unavailable}</TooltipContent>
      </Tooltip>
      <span id={reasonId} hidden>
        {unavailable}
      </span>
    </>
  )
}

export function RunKindChip({
  value,
  allowed,
  picked,
  onChange,
}: {
  value: RunKind
  allowed: readonly RunKind[]
  picked: boolean
  onChange: (kind: RunKind) => void
}) {
  const items = runKinds.map((kind) => ({
    value: kind,
    label: runKindLabels[kind],
    unavailable: allowed.includes(kind) ? undefined : kindUnavailableText(kind),
  }))
  return (
    <Select<RunKind>
      items={items}
      value={value}
      onValueChange={(next) => {
        if (next !== null) onChange(next)
      }}
    >
      <SelectTrigger
        size="sm"
        aria-label="Run kind"
        title={
          picked
            ? "The kind you chose for this message"
            : "Inferred from your words. Choose another kind."
        }
        className={cn(
          composerChipSelectClass,
          "w-fit flex-none gap-1 rounded-chip border-0 bg-primary-container px-2 font-medium text-on-primary-container narrow:h-7 [&_svg:not([class*='size-'])]:size-3"
        )}
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false} align="start" side="top">
        {items.map((item) => (
          <RunKindItem key={item.value} {...item} />
        ))}
      </SelectContent>
    </Select>
  )
}

export function RecipientLine({
  recipient,
  picker,
  landing,
  onlyYou,
  runHint,
}: {
  recipient: string
  picker?: ReactNode
  landing?: string
  onlyYou: boolean
  runHint: string | null
}) {
  if (runHint !== null) {
    return (
      <p className="flex min-w-0 items-center gap-2 text-xs text-muted-foreground">
        <span
          aria-hidden="true"
          className="size-1.5 flex-none rounded-full bg-primary"
        />
        {runHint}
      </p>
    )
  }
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1 text-xs whitespace-nowrap text-muted-foreground">
      {picker ?? (
        <span className="flex items-center gap-1.5">
          <span
            aria-hidden="true"
            className="grid size-4 flex-none place-items-center rounded-full bg-primary text-primary-foreground"
          >
            <AgentMark size={9} />
          </span>
          {recipient}
        </span>
      )}
      <span aria-hidden="true">·</span>
      <span className="flex items-center gap-1">
        {onlyYou ? (
          <LockIcon aria-hidden="true" className="size-3" />
        ) : (
          <UsersIcon aria-hidden="true" className="size-3" />
        )}
        {onlyYou ? "Only you" : "Everyone here"}
      </span>
      {landing === undefined ? null : (
        <>
          <span aria-hidden="true">·</span>
          <span className="flex items-center gap-1">
            <MessageSquareIcon aria-hidden="true" className="size-3" />
            {landing}
          </span>
        </>
      )}
    </div>
  )
}

export function ModelControl({ compact }: { compact: boolean }) {
  const { choice, hidden, models, chooseModel, chooseEffort } = useModelChoice()
  if (hidden || choice === null) return null
  const text = choiceText(choice)
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        aria-label={`Model: ${choice.entry.label}${
          choice.effort === null ? "" : `, effort ${effortName(choice.effort)}`
        }`}
        title={text}
        className={cn(
          "flex flex-none items-center gap-1 rounded-chip text-xs text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring",
          "ml-auto",
          compact ? "size-11 justify-center" : "h-7 min-w-0 px-2"
        )}
      >
        {compact ? (
          <CpuIcon aria-hidden="true" className="size-[18px]" />
        ) : (
          <>
            <span className="truncate">{text}</span>
            <ChevronDownIcon aria-hidden="true" className="size-3 flex-none" />
          </>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent side="top" align="end" className="w-72">
        <DropdownMenuRadioGroup
          value={choice.entry.id}
          onValueChange={(id) => {
            const entry = models.find((model) => model.id === id)
            if (entry !== undefined) chooseModel(entry)
          }}
        >
          {providerGroups(models).map((group) => (
            <DropdownMenuGroup key={group.provider}>
              <DropdownMenuLabel>{group.label}</DropdownMenuLabel>
              {group.models.map((entry) => (
                <DropdownMenuRadioItem
                  key={entry.id}
                  value={entry.id}
                  className="rounded-control text-13"
                >
                  <span className="flex-1 truncate">{entry.label}</span>
                  {entry.priced ? null : (
                    <span className="text-xs text-muted-foreground">
                      No price
                    </span>
                  )}
                </DropdownMenuRadioItem>
              ))}
            </DropdownMenuGroup>
          ))}
        </DropdownMenuRadioGroup>
        {choice.entry.efforts.length === 0 ? null : (
          <>
            <DropdownMenuSeparator />
            <EffortSlider
              efforts={choice.entry.efforts}
              effort={choice.effort}
              defaultEffort={choice.entry.default_effort}
              compact={compact}
              onChange={chooseEffort}
            />
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
