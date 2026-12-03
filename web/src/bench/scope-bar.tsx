import { useId, useState, type ReactNode, type SubmitEvent } from "react"
import { useQuery } from "@tanstack/react-query"
import { ChevronDownIcon } from "lucide-react"

import { StatusLabel } from "@/components/status-label"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@/components/ui/combobox"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Popover,
  PopoverContent,
  PopoverDescription,
  PopoverTitle,
  PopoverTrigger,
} from "@/components/ui/popover"
import { TimeRangeControl } from "@/dashboards/time-range-picker"
import { useDatasources } from "@/datasources/queries"
import { useNarrow } from "@/lib/use-narrow"
import { cn } from "@/lib/utils"

import { BenchSetup } from "./bench-setup"
import { signalServicesQuery } from "./queries"
import {
  asOfText,
  datasourcesInScope,
  healthOf,
  healthyCountText,
  readAsOf,
  scopeLine,
  servicesText,
  signalWindowOf,
  toggled,
  windowText,
  type ScopeDraft,
} from "./scope"

type Props = {
  value: ScopeDraft
  onChange: (next: ScopeDraft) => void
  editable: boolean
  pending?: boolean
  admin: boolean
}

const shownDatasources = 5

function zoneChoices(current: string): string[] {
  const named = Intl.supportedValuesOf("timeZone").filter(
    (zone) => zone !== "UTC"
  )
  const choices = ["UTC", ...named]
  return choices.includes(current) ? choices : [current, ...choices]
}

export function ZoneControl({
  value,
  disabled,
  onChange,
}: {
  value: string
  disabled: boolean
  onChange: (zone: string) => void
}) {
  return (
    <Combobox
      items={zoneChoices(value)}
      value={value}
      disabled={disabled}
      onValueChange={(next) => {
        if (next !== null) onChange(next)
      }}
    >
      <ComboboxInput
        aria-label={`Time zone: ${value}`}
        placeholder="Search time zones"
        className="h-[30px] w-40"
      />
      <ComboboxContent align="start" className="min-w-56">
        <ComboboxEmpty>No time zones found</ComboboxEmpty>
        <ComboboxList>
          {(zone: string) => (
            <ComboboxItem key={zone} value={zone}>
              {zone}
            </ComboboxItem>
          )}
        </ComboboxList>
      </ComboboxContent>
    </Combobox>
  )
}

function ChoiceList({
  label,
  items,
  chosen,
  disabled,
  onToggle,
}: {
  label: string
  items: { id: string; label: ReactNode }[]
  chosen: readonly string[]
  disabled: boolean
  onToggle: (id: string) => void
}) {
  return (
    <ul
      aria-label={label}
      className="flex max-h-64 flex-col gap-1.5 overflow-auto"
    >
      {items.map((item) => (
        <li key={item.id}>
          <Label className="gap-2 text-[13px] font-normal">
            <Checkbox
              checked={chosen.includes(item.id)}
              disabled={disabled}
              onCheckedChange={() => onToggle(item.id)}
            />
            {item.label}
          </Label>
        </li>
      ))}
    </ul>
  )
}

function DatasourceControl({ value, onChange, editable, pending }: Props) {
  const datasources = useDatasources()
  const all = datasources.data ?? []
  const inScope = datasourcesInScope(value, all)
  const shown = inScope.slice(0, shownDatasources)
  const more = inScope.length - shown.length
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1">
      <span className="text-muted-foreground">Datasources</span>
      {datasources.data === undefined ? (
        <span className="text-muted-foreground">
          {datasources.isError ? "could not be read" : "Loading..."}
        </span>
      ) : all.length === 0 ? (
        <span className="text-muted-foreground">none yet</span>
      ) : (
        <>
          <ul aria-label="Datasources in scope" className="contents">
            {shown.map((datasource) => {
              const health = healthOf(datasource)
              return (
                <li
                  key={datasource.uid}
                  title={
                    datasource.latency_ms === undefined
                      ? undefined
                      : `Last check took ${datasource.latency_ms} ms`
                  }
                >
                  <StatusLabel tone={health.tone}>
                    {datasource.name}, {health.word}
                  </StatusLabel>
                </li>
              )
            })}
            {more > 0 ? (
              <li className="text-muted-foreground">+{more}</li>
            ) : null}
          </ul>
          {editable ? (
            <Popover>
              <PopoverTrigger
                render={
                  <Button
                    variant="outline"
                    size="xs"
                    disabled={pending}
                    aria-label={`Choose datasources, ${healthyCountText(inScope)}`}
                  />
                }
              >
                {healthyCountText(inScope)}
                <ChevronDownIcon aria-hidden="true" />
              </PopoverTrigger>
              <PopoverContent align="start">
                <PopoverTitle>Datasources</PopoverTitle>
                <PopoverDescription className="text-xs">
                  The agent reads only these. None chosen means every datasource
                  you can read.
                </PopoverDescription>
                <ChoiceList
                  label="Datasources"
                  items={all.map((datasource) => ({
                    id: datasource.uid,
                    label: (
                      <span>
                        {datasource.name}{" "}
                        <span className="text-muted-foreground">
                          {datasource.type}, {healthOf(datasource).word}
                        </span>
                      </span>
                    ),
                  }))}
                  chosen={value.datasourceUids}
                  disabled={pending === true}
                  onToggle={(uid) =>
                    onChange({
                      ...value,
                      datasourceUids: toggled(value.datasourceUids, uid),
                    })
                  }
                />
              </PopoverContent>
            </Popover>
          ) : (
            <span className="text-muted-foreground">
              {healthyCountText(inScope)}
            </span>
          )}
        </>
      )}
    </div>
  )
}

function ServiceControl({ value, onChange, editable, pending }: Props) {
  const [open, setOpen] = useState(false)
  const services = useQuery({
    ...signalServicesQuery(signalWindowOf(value)),
    enabled: open,
  })
  const names = services.data?.services.map((service) => service.name) ?? []
  const items = [
    ...value.services.filter((name) => !names.includes(name)),
    ...names,
  ]
  const text = servicesText(value.services)
  if (!editable) {
    return (
      <span>
        <span className="text-muted-foreground">Services </span>
        {text}
      </span>
    )
  }
  return (
    <div className="flex items-center gap-2">
      <span className="text-muted-foreground">Services</span>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger
          render={
            <Button
              variant="outline"
              size="xs"
              disabled={pending}
              aria-label={`Choose services, ${text}`}
            />
          }
        >
          {text}
          <ChevronDownIcon aria-hidden="true" />
        </PopoverTrigger>
        <PopoverContent align="start">
          <PopoverTitle>Services</PopoverTitle>
          <PopoverDescription className="text-xs">
            The agent focuses on these, and may still read others when the
            question needs them.
          </PopoverDescription>
          {services.data === undefined && value.services.length === 0 ? (
            <p className="text-[13px] text-muted-foreground">
              {services.isError
                ? "The services could not be read."
                : "Reading the services your datasources hold..."}
            </p>
          ) : items.length === 0 ? (
            <p className="text-[13px] text-muted-foreground">
              No services were seen in this window.
            </p>
          ) : (
            <ChoiceList
              label="Services"
              items={items.map((name) => ({ id: name, label: name }))}
              chosen={value.services}
              disabled={pending === true}
              onToggle={(name) =>
                onChange({ ...value, services: toggled(value.services, name) })
              }
            />
          )}
        </PopoverContent>
      </Popover>
    </div>
  )
}

function AsOfControl({ value, onChange, pending }: Props) {
  const [open, setOpen] = useState(false)
  const [text, setText] = useState("")
  const [problem, setProblem] = useState<string | null>(null)
  const inputId = useId()
  const problemId = useId()

  function replay(event: SubmitEvent) {
    event.preventDefault()
    const read = readAsOf(text, value.timeZone)
    if ("problem" in read) {
      setProblem(read.problem)
      return
    }
    onChange({ ...value, asOf: read.value })
    setOpen(false)
  }

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        setProblem(null)
      }}
    >
      <PopoverTrigger
        render={<Button variant="ghost" size="xs" disabled={pending} />}
      >
        {value.asOf === null
          ? "As of now"
          : `As of ${asOfText(value.asOf, value.timeZone)}`}
      </PopoverTrigger>
      <PopoverContent align="end">
        <PopoverTitle>Replay as of a time</PopoverTitle>
        <PopoverDescription className="text-xs">
          Every run reads data up to that moment, so you can ask about a past
          incident as it looked then. Only Admins can set it.
        </PopoverDescription>
        <form onSubmit={replay} className="flex flex-col gap-2">
          <Label htmlFor={inputId} className="text-[13px]">
            Time in {value.timeZone}
          </Label>
          <Input
            id={inputId}
            value={text}
            placeholder="2026-11-14 09:00"
            aria-invalid={problem !== null || undefined}
            aria-describedby={problem === null ? undefined : problemId}
            onChange={(event) => {
              setText(event.target.value)
              setProblem(null)
            }}
          />
          {problem === null ? null : (
            <p id={problemId} role="alert" className="text-xs text-destructive">
              {problem}
            </p>
          )}
          <Button type="submit" size="sm" className="self-start">
            Replay
          </Button>
        </form>
      </PopoverContent>
    </Popover>
  )
}

function ReplayNote({ value, onChange, editable, pending }: Props) {
  if (value.asOf === null) return null
  return (
    <div
      role="note"
      className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t px-3 py-2 text-[13px]"
    >
      <span>
        Replaying as of {asOfText(value.asOf, value.timeZone)}. Every query
        reads data up to that moment; nothing after it exists for this chat.
      </span>
      {editable ? (
        <Button
          variant="outline"
          size="xs"
          disabled={pending}
          onClick={() => onChange({ ...value, asOf: null })}
        >
          Back to now
        </Button>
      ) : null}
    </div>
  )
}

function ScopeControls(props: Props) {
  const { value, onChange, editable, pending, admin } = props
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2 px-3 py-2">
      {editable ? (
        <div className="flex flex-wrap items-center gap-2">
          <TimeRangeControl
            value={{ from: value.from, to: value.to }}
            zone={value.timeZone}
            onChange={(range) => onChange({ ...value, ...range })}
          />
          <ZoneControl
            value={value.timeZone}
            disabled={pending === true}
            onChange={(timeZone) => onChange({ ...value, timeZone })}
          />
        </div>
      ) : (
        <span>
          {windowText(value)}{" "}
          <span className="text-muted-foreground">{value.timeZone}</span>
        </span>
      )}
      <DatasourceControl {...props} />
      <ServiceControl {...props} />
      {editable && admin ? (
        <div className="ml-auto">
          <AsOfControl {...props} />
        </div>
      ) : null}
    </div>
  )
}

export function ScopeBar(props: Props) {
  const narrow = useNarrow()
  const [expanded, setExpanded] = useState(false)
  const datasources = useDatasources()
  const all = datasources.data ?? []
  const panelId = useId()
  const line = scopeLine(
    props.value,
    datasourcesInScope(props.value, all).length,
    all.length
  )
  const empty = datasources.data !== undefined && all.length === 0
  return (
    <>
      <section
        aria-label="Scope of this chat"
        className="w-full rounded-card border text-[13px]"
      >
        {narrow ? (
          <button
            type="button"
            aria-expanded={expanded}
            aria-controls={panelId}
            onClick={() => setExpanded((open) => !open)}
            className="flex w-full min-w-0 items-center gap-2 rounded-card px-3 py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <span className="min-w-0 flex-1 truncate">{line}</span>
            <ChevronDownIcon
              aria-hidden="true"
              className={cn(
                "size-4 flex-none motion-safe:transition-transform",
                expanded && "rotate-180"
              )}
            />
          </button>
        ) : null}
        <div id={panelId} hidden={narrow && !expanded}>
          <ScopeControls {...props} />
        </div>
        <ReplayNote {...props} />
      </section>
      {empty && props.editable ? <BenchSetup /> : null}
    </>
  )
}
