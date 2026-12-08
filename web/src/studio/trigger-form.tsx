import { useId, useState, type ReactNode, type SubmitEvent } from "react"
import { useQuery } from "@tanstack/react-query"
import { LoaderCircleIcon } from "lucide-react"

import { problemText } from "@/api/errors"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { UnitInput } from "@/components/ui/unit-input"
import { datasourcesQuery } from "@/datasources/queries"
import { foldersQuery } from "@/folders/queries"
import {
  allEventTypes,
  eventTypeLabels,
  toggleEventType,
} from "@/settings/webhooks/event-types"

import { BacktestResult } from "./backtest-result"
import {
  createTriggerBody,
  emptyTriggerForm,
  triggerFormOf,
  updateTriggerBody,
  type ScopeKind,
  type TriggerFormState,
} from "./trigger-form-state"
import { kindText, signalText, signalUnit } from "./trigger-text"
import {
  triggerProblems,
  useBacktestTrigger,
  useCreateTrigger,
  useUpdateTrigger,
  type SavedAgentTrigger,
} from "./triggers"
import type { SavedAgent } from "./queries"

type Item<T extends string> = { value: T; label: string }

function Pick<T extends string>({
  label,
  placeholder,
  value,
  items,
  onChange,
  className = "min-w-40",
}: {
  label: string
  placeholder: string
  value: T
  items: readonly Item<T>[]
  onChange: (next: T) => void
  className?: string
}) {
  return (
    <Select
      items={items}
      value={value}
      onValueChange={(next: string | null) => {
        const chosen = items.find((item) => item.value === next)
        if (chosen !== undefined) onChange(chosen.value)
      }}
    >
      <SelectTrigger aria-label={label} className={className}>
        <SelectValue placeholder={placeholder} />
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false} align="start">
        {items.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

function Field({
  label,
  htmlFor,
  hint,
  children,
}: {
  label: string
  htmlFor?: string
  hint?: string
  children: ReactNode
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={htmlFor} className="text-sm font-semibold">
        {label}
      </Label>
      {children}
      {hint === undefined ? null : (
        <p className="text-xs text-muted-foreground">{hint}</p>
      )}
    </div>
  )
}

const kindItems: readonly Item<SavedAgentTrigger["kind"]>[] = [
  { value: "event", label: kindText.event },
  { value: "rule", label: kindText.rule },
  { value: "schedule", label: kindText.schedule },
]

const scopeItems: readonly Item<ScopeKind>[] = [
  { value: "any", label: "Anything the owner can see" },
  { value: "dashboard", label: "One dashboard" },
  { value: "folder", label: "One folder" },
  { value: "observation", label: "One observation" },
]

const signalItems = [
  { value: "error_rate", label: signalText.error_rate },
  { value: "p95_latency_ms", label: signalText.p95_latency_ms },
  { value: "request_rate", label: signalText.request_rate },
] as const

const comparisonItems = [
  { value: "above", label: "above" },
  { value: "below", label: "below" },
] as const

type Change = (patch: Partial<TriggerFormState>) => void

function EventFields({
  form,
  change,
}: {
  form: TriggerFormState
  change: Change
}) {
  const folders = useQuery(foldersQuery()).data
  const scopeId = useId()
  return (
    <>
      <Field label="Activity that wakes it">
        <ul
          aria-label="Event types"
          className="flex max-h-56 flex-col gap-1 overflow-auto rounded-card border p-2"
        >
          {allEventTypes.map((type) => (
            <li key={type}>
              <Label className="gap-2 py-1 font-normal">
                <Checkbox
                  checked={form.eventTypes.includes(type)}
                  onCheckedChange={(on) =>
                    change({
                      eventTypes: toggleEventType(form.eventTypes, type, on),
                    })
                  }
                />
                {eventTypeLabels[type]}
              </Label>
            </li>
          ))}
        </ul>
      </Field>
      <Field label="Where">
        <div className="flex flex-wrap gap-3">
          <Pick
            label="Scope"
            placeholder="Choose a scope"
            value={form.scopeKind}
            items={scopeItems}
            className="min-w-56"
            onChange={(scopeKind) => change({ scopeKind, scopeId: "" })}
          />
          {form.scopeKind === "folder" ? (
            <Pick
              label="Folder"
              placeholder="Choose a folder"
              value={form.scopeId}
              items={(folders ?? []).map((folder) => ({
                value: folder.id,
                label: folder.title,
              }))}
              className="min-w-48"
              onChange={(id) => change({ scopeId: id })}
            />
          ) : null}
          {form.scopeKind === "dashboard" ||
          form.scopeKind === "observation" ? (
            <Input
              id={scopeId}
              aria-label={`Id of the ${form.scopeKind}`}
              autoComplete="off"
              className="w-80"
              placeholder="Id from its address"
              value={form.scopeId}
              onChange={(event) => change({ scopeId: event.target.value })}
            />
          ) : null}
        </div>
      </Field>
    </>
  )
}

function RuleFields({
  agent,
  form,
  change,
}: {
  agent: SavedAgent
  form: TriggerFormState
  change: Change
}) {
  const serviceId = useId()
  const thresholdId = useId()
  const holdId = useId()
  const datasources = useQuery(datasourcesQuery()).data
  const readable = (datasources ?? []).filter(
    (datasource) =>
      datasource.type === "prometheus" &&
      (agent.datasource_uids.length === 0 ||
        agent.datasource_uids.includes(datasource.uid))
  )
  return (
    <>
      <Field label="Watch">
        <div className="flex flex-wrap items-center gap-3">
          <Pick
            label="Signal"
            placeholder="Choose a signal"
            value={form.signal}
            items={signalItems}
            onChange={(signal) => change({ signal })}
          />
          <span className="text-[13px]">of</span>
          <Input
            id={serviceId}
            aria-label="Service"
            autoComplete="off"
            className="w-48"
            placeholder="checkout"
            value={form.service}
            onChange={(event) => change({ service: event.target.value })}
          />
        </div>
      </Field>
      <Field label="When it is" htmlFor={thresholdId}>
        <div className="flex flex-wrap items-center gap-3">
          <Pick
            label="Comparison"
            placeholder="Choose above or below"
            value={form.comparison}
            items={comparisonItems}
            className="min-w-28"
            onChange={(comparison) => change({ comparison })}
          />
          <UnitInput
            id={thresholdId}
            inputMode="decimal"
            autoComplete="off"
            groupClassName="w-48"
            suffix={signalUnit[form.signal].trim()}
            value={form.threshold}
            onChange={(event) => change({ threshold: event.target.value })}
          />
        </div>
      </Field>
      <Field label="For" htmlFor={holdId}>
        <UnitInput
          id={holdId}
          inputMode="decimal"
          autoComplete="off"
          groupClassName="w-40"
          suffix="minutes"
          value={form.holdMinutes}
          onChange={(event) => change({ holdMinutes: event.target.value })}
        />
      </Field>
      <Field
        label="Read from"
        hint="Prometheus datasources this agent may read, with span metrics."
      >
        <Pick
          label="Datasource"
          placeholder="Choose a datasource"
          value={form.datasourceUid}
          items={readable.map((datasource) => ({
            value: datasource.uid,
            label: datasource.name,
          }))}
          className="min-w-56"
          onChange={(uid) => change({ datasourceUid: uid })}
        />
      </Field>
      <p className="text-xs text-muted-foreground">
        The server checks this rule every minute with a fixed query it builds
        itself, under the usual read limits. The model is called only when the
        rule fires.
      </p>
    </>
  )
}

type Props = {
  agent: SavedAgent
  trigger?: SavedAgentTrigger
  onClose: () => void
}

export function TriggerForm({ agent, trigger, onClose }: Props) {
  const everyId = useId()
  const cooldownId = useId()
  const create = useCreateTrigger(agent.id)
  const update = useUpdateTrigger(agent.id)
  const backtest = useBacktestTrigger(agent.id)
  const [form, setForm] = useState<TriggerFormState>(
    trigger === undefined ? emptyTriggerForm : triggerFormOf(trigger)
  )
  const [shown, setShown] = useState<string | null>(null)
  const pending = create.isPending || update.isPending

  function change(patch: Partial<TriggerFormState>) {
    setForm((current) => ({ ...current, ...patch }))
    setShown(null)
    backtest.reset()
  }

  const failed = (error: unknown) =>
    setShown(problemText(error, triggerProblems))

  function submit(event: SubmitEvent) {
    event.preventDefault()
    if (pending) return
    if (trigger === undefined) {
      const built = createTriggerBody(form)
      if ("problem" in built) {
        setShown(built.problem)
        return
      }
      create.mutate(built.body, { onSuccess: onClose, onError: failed })
      return
    }
    const built = updateTriggerBody(form)
    if ("problem" in built) {
      setShown(built.problem)
      return
    }
    update.mutate(
      { triggerId: trigger.id, body: built.body },
      { onSuccess: onClose, onError: failed }
    )
  }

  function runBacktest() {
    const built = createTriggerBody(form)
    if ("problem" in built) {
      setShown(built.problem)
      return
    }
    backtest.mutate(built.body, { onError: failed })
  }

  return (
    <form
      onSubmit={submit}
      aria-label={trigger === undefined ? "Add a trigger" : "Edit trigger"}
      className="flex flex-col gap-4 rounded-card border p-4"
    >
      {trigger === undefined ? (
        <Field label="Wakes it on">
          <Pick
            label="Kind"
            placeholder="Choose what wakes it"
            value={form.kind}
            items={kindItems}
            onChange={(kind) => change({ kind })}
          />
        </Field>
      ) : null}
      {form.kind === "event" ? (
        <EventFields form={form} change={change} />
      ) : null}
      {form.kind === "rule" ? (
        <RuleFields agent={agent} form={form} change={change} />
      ) : null}
      {form.kind === "schedule" ? (
        <Field label="Every" htmlFor={everyId}>
          <UnitInput
            id={everyId}
            inputMode="decimal"
            autoComplete="off"
            groupClassName="w-40"
            suffix="minutes"
            value={form.everyMinutes}
            onChange={(event) => change({ everyMinutes: event.target.value })}
          />
        </Field>
      ) : null}
      <Field
        label="Quiet time after a wake"
        htmlFor={cooldownId}
        hint="Empty keeps the default, 30 minutes; a schedule has none unless you give one."
      >
        <UnitInput
          id={cooldownId}
          inputMode="decimal"
          autoComplete="off"
          groupClassName="w-40"
          suffix="minutes"
          value={form.cooldownMinutes}
          onChange={(event) => change({ cooldownMinutes: event.target.value })}
        />
      </Field>
      {backtest.data === undefined ? null : (
        <BacktestResult result={backtest.data} />
      )}
      {shown === null ? null : (
        <Alert variant="destructive">
          <AlertDescription>{shown}</AlertDescription>
        </Alert>
      )}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={pending} aria-busy={pending}>
          {pending ? (
            <LoaderCircleIcon
              aria-hidden="true"
              className="motion-safe:animate-spin"
            />
          ) : null}
          {trigger === undefined ? "Add trigger" : "Save trigger"}
        </Button>
        <Button
          type="button"
          variant="outline"
          disabled={backtest.isPending}
          aria-busy={backtest.isPending}
          onClick={runBacktest}
        >
          Backtest
        </Button>
        <Button type="button" variant="outline" onClick={onClose}>
          Cancel
        </Button>
      </div>
    </form>
  )
}
