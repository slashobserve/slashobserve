import { Toggle } from "@base-ui/react/toggle"
import { ToggleGroup } from "@base-ui/react/toggle-group"
import { CpuIcon, LockIcon, UsersIcon } from "lucide-react"

import { agentLabel } from "@/chat/agent-label"
import { AgentMark } from "@/components/agent-mark"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
} from "@/components/ui/select"
import { cn } from "@/lib/utils"
import { useAgentInfo } from "@/observe/queries"

import {
  agentModelText,
  kindUnavailableText,
  runKindLabels,
  runKinds,
  type RunKind,
} from "./composer-kind"
import { useModelChoice } from "./model-choice"

export function RunKindControl({
  value,
  allowed,
  onChange,
  wide,
}: {
  value: RunKind | null
  allowed: readonly RunKind[]
  onChange: (kind: RunKind) => void
  wide: boolean
}) {
  return (
    <ToggleGroup<RunKind>
      aria-label="Run kind"
      value={value === null ? [] : [value]}
      onValueChange={(next) => {
        const kind = next[0]
        if (kind !== undefined) onChange(kind)
      }}
      className={cn(
        "flex flex-none items-center gap-0.5 rounded-control bg-muted p-px",
        wide ? "w-full" : "w-fit"
      )}
    >
      {runKinds.map((kind) => {
        const offered = allowed.includes(kind)
        return (
          <Toggle<RunKind>
            key={kind}
            value={kind}
            disabled={!offered}
            title={offered ? undefined : kindUnavailableText(kind)}
            className={cn(
              "h-6 rounded-chip px-2.5 text-[13px] text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50 disabled:hover:text-muted-foreground data-[pressed]:bg-background data-[pressed]:font-medium data-[pressed]:text-foreground narrow:h-7"
            )}
          >
            {runKindLabels[kind]}
          </Toggle>
        )
      })}
    </ToggleGroup>
  )
}

export function ComposerFooter({
  recipient,
  onlyYou,
  runHint,
}: {
  recipient: string
  onlyYou: boolean
  runHint: string | null
}) {
  const agent = useAgentInfo()
  const choice = useModelChoice()
  const modelText = agentModelText(
    agent.data === undefined
      ? undefined
      : { model: choice.model ?? agent.data.model, effort: agent.data.effort }
  )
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
      {modelText === null ? null : (
        <>
          <span aria-hidden="true">·</span>
          {choice.models.length > 1 && choice.model !== null ? (
            <ModelPicker
              models={choice.models}
              value={choice.model}
              text={modelText}
              onChange={choice.choose}
            />
          ) : (
            <span className="font-mono">{modelText}</span>
          )}
        </>
      )}
    </p>
  )
}

export function DockedModel() {
  const agent = useAgentInfo()
  const choice = useModelChoice()
  const name = agentLabel(
    agent.data === undefined
      ? undefined
      : { model: choice.model ?? agent.data.model, effort: agent.data.effort }
  )
  if (name === null) return null
  if (choice.models.length < 2 || choice.model === null) {
    return (
      <span className="truncate text-xs text-muted-foreground">{name}</span>
    )
  }
  return (
    <ModelPicker
      models={choice.models}
      value={choice.model}
      text={name}
      onChange={choice.choose}
    />
  )
}

export function PhoneModelPicker() {
  const choice = useModelChoice()
  if (choice.models.length < 2 || choice.model === null) return null
  return (
    <ModelPicker
      models={choice.models}
      value={choice.model}
      text={choice.model}
      onChange={choice.choose}
      compact
    />
  )
}

function ModelPicker({
  models,
  value,
  text,
  onChange,
  compact = false,
}: {
  models: readonly string[]
  value: string
  text: string
  onChange: (model: string) => void
  compact?: boolean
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
          aria-label={`Model: ${text}`}
          title={text}
          icon={<span className="hidden" />}
          className="size-11 justify-center border-0 p-0 text-muted-foreground hover:text-foreground data-[size=default]:h-11"
        >
          <CpuIcon aria-hidden="true" className="size-[18px]" />
        </SelectTrigger>
      ) : (
        <SelectTrigger
          size="sm"
          aria-label="Model"
          className="gap-0.5 border-0 px-1 py-0 font-mono text-xs text-muted-foreground hover:text-foreground data-[size=sm]:h-5 [&_svg:not([class*='size-'])]:size-3"
        >
          {text}
        </SelectTrigger>
      )}
      <SelectContent
        alignItemWithTrigger={false}
        align={compact ? "end" : "start"}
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
