import { CpuIcon, LockIcon, UsersIcon } from "lucide-react"

import { AgentMark } from "@/components/agent-mark"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { useAgentInfo } from "@/observe/queries"

import {
  agentModelText,
  kindUnavailableText,
  runKindLabels,
  runKinds,
  type RunKind,
} from "./composer-kind"
import { useModelChoice } from "./model-choice"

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
        className="w-fit flex-none gap-1 rounded-chip border-0 bg-primary-container px-2 py-0 text-xs font-medium text-on-primary-container data-[size=sm]:h-6 data-[size=sm]:rounded-chip narrow:data-[size=sm]:h-7 [&_svg:not([class*='size-'])]:size-3"
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false} align="start" side="top">
        {items.map((item) => (
          <SelectItem
            key={item.value}
            value={item.value}
            disabled={item.unavailable !== undefined}
          >
            {item.unavailable === undefined ? (
              item.label
            ) : (
              <span className="flex max-w-64 flex-col">
                <span>{item.label}</span>
                <span className="text-xs whitespace-normal text-muted-foreground">
                  {item.unavailable}
                </span>
              </span>
            )}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

export function RecipientLine({
  recipient,
  onlyYou,
  runHint,
}: {
  recipient: string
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
    <p className="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1 text-xs text-muted-foreground">
      <span className="flex items-center gap-1.5">
        <span
          aria-hidden="true"
          className="grid size-4 flex-none place-items-center rounded-full bg-primary text-primary-foreground"
        >
          <AgentMark size={9} />
        </span>
        {recipient}
      </span>
      <span aria-hidden="true">·</span>
      <span className="flex items-center gap-1">
        {onlyYou ? (
          <LockIcon aria-hidden="true" className="size-3" />
        ) : (
          <UsersIcon aria-hidden="true" className="size-3" />
        )}
        {onlyYou ? "Only you" : "Everyone here"}
      </span>
    </p>
  )
}

export function ModelControl({ compact }: { compact: boolean }) {
  const agent = useAgentInfo()
  const choice = useModelChoice()
  const text = agentModelText(
    agent.data === undefined || !agent.data.available
      ? undefined
      : { model: choice.model ?? agent.data.model, effort: agent.data.effort }
  )
  if (text === null) return null
  if (choice.models.length < 2 || choice.model === null) {
    return compact ? null : (
      <span className="min-w-0 truncate font-mono text-xs text-muted-foreground">
        {text}
      </span>
    )
  }
  return (
    <ModelPicker
      models={choice.models}
      value={choice.model}
      text={text}
      onChange={choice.choose}
      compact={compact}
    />
  )
}

function ModelPicker({
  models,
  value,
  text,
  onChange,
  compact,
}: {
  models: readonly string[]
  value: string
  text: string
  onChange: (model: string) => void
  compact: boolean
}) {
  const items = models.map((model) => ({ value: model, label: model }))
  return (
    <Select
      items={items}
      value={value}
      onValueChange={(next) => {
        if (next !== null) onChange(next)
      }}
    >
      {compact ? (
        <SelectTrigger
          aria-label={`Model: ${value}`}
          title={text}
          icon={<span className="hidden" />}
          className="size-11 justify-center rounded-full border-0 p-0 text-muted-foreground hover:text-foreground data-[size=default]:h-11"
        >
          <CpuIcon aria-hidden="true" className="size-[18px]" />
        </SelectTrigger>
      ) : (
        <SelectTrigger
          size="sm"
          aria-label="Model"
          className="min-w-0 gap-0.5 rounded-full border-0 px-2 py-0 font-mono text-xs text-muted-foreground hover:text-foreground data-[size=sm]:h-7 [&_svg:not([class*='size-'])]:size-3"
        >
          <span className="truncate">{text}</span>
        </SelectTrigger>
      )}
      <SelectContent
        alignItemWithTrigger={false}
        align="end"
        side="top"
        className="w-auto"
      >
        {items.map((item, index) => (
          <SelectItem key={item.value} value={item.value}>
            <span className="font-mono text-xs">{item.label}</span>
            {index === 0 ? (
              <span className="text-xs text-muted-foreground">default</span>
            ) : null}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}
