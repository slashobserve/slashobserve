import { useId, useState, type ReactNode, type SubmitEvent } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { LoaderCircleIcon } from "lucide-react"

import { problemText } from "@/api/errors"
import { PageHeader } from "@/components/page-header"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button, buttonVariants } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  FieldError,
  focusFirstInvalid,
  invalidProps,
} from "@/components/ui/field-error"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Textarea } from "@/components/ui/textarea"
import { datasourcesQuery } from "@/datasources/queries"
import { foldersQuery } from "@/folders/queries"
import { useModelCatalogue } from "@/observe/queries"
import { usersQuery } from "@/people/queries"
import { teamsQuery } from "@/people/teams"
import { cn } from "@/lib/utils"

import {
  createBody,
  formProblem,
  noExtras,
  toggled,
  triggerProblems,
  updateBody,
  type DraftExtras,
  type FormField,
  type FormProblem,
  type FormState,
} from "./form-state"
import {
  savedAgentProblems,
  savedAgentToolsQuery,
  useCreateSavedAgent,
  useUpdateSavedAgent,
  type SavedAgent,
} from "./queries"
import { cooldownText, triggerSentence } from "./trigger-text"

type Choice = { id: string; label: string; note?: string }

function Group({
  title,
  hint,
  children,
}: {
  title: string
  hint?: string
  children: ReactNode
}) {
  return (
    <fieldset className="flex flex-col gap-1.5">
      <legend className="text-sm font-semibold">{title}</legend>
      {hint === undefined ? null : (
        <p className="text-xs text-muted-foreground">{hint}</p>
      )}
      {children}
    </fieldset>
  )
}

type Person = { id: string; name: string }

function keptLabel(kept: readonly Person[], id: string) {
  const found = kept.find((person) => person.id === id)
  if (found === undefined) return id
  return found.name === "" ? "Unavailable" : found.name
}

function CheckList({
  label,
  choices,
  selected,
  onChange,
  empty,
  kept = [],
}: {
  label: string
  choices: readonly Choice[]
  selected: readonly string[]
  onChange: (next: string[]) => void
  empty: string
  kept?: readonly Person[]
}) {
  const known = new Set(choices.map((choice) => choice.id))
  const stale = selected.filter((id) => !known.has(id))
  const all: Choice[] = [
    ...choices,
    ...stale.map((id) => ({
      id,
      label: keptLabel(kept, id),
      note: "No longer offered",
    })),
  ]
  if (all.length === 0) {
    return <p className="text-[13px] text-muted-foreground">{empty}</p>
  }
  return (
    <ul
      aria-label={label}
      className="flex max-h-56 flex-col gap-1 overflow-auto rounded-card border p-2"
    >
      {all.map((choice) => (
        <li key={choice.id}>
          <Label className="items-start gap-2 py-1 font-normal">
            <Checkbox
              className="mt-0.5"
              checked={selected.includes(choice.id)}
              onCheckedChange={() => onChange(toggled(selected, choice.id))}
            />
            <span className="flex min-w-0 flex-col gap-0.5 leading-snug">
              <span className="wrap-anywhere">{choice.label}</span>
              {choice.note === undefined || choice.note === "" ? null : (
                <span className="text-xs text-muted-foreground">
                  {choice.note}
                </span>
              )}
            </span>
          </Label>
        </li>
      ))}
    </ul>
  )
}

function ModelFields({
  form,
  change,
}: {
  form: FormState
  change: (patch: Partial<FormState>) => void
}) {
  const catalogue = useModelCatalogue().data
  if (catalogue === undefined || catalogue.models.length === 0) {
    return (
      <p className="text-[13px] text-muted-foreground">
        The server picks the model.
      </p>
    )
  }
  const models = [
    { value: "", label: "Server default" },
    ...catalogue.models.map((m) => ({ value: m.id, label: m.label })),
  ]
  const efforts =
    catalogue.models.find((m) => m.id === form.model)?.efforts ?? []
  const effortItems = [
    { value: "", label: "Model default" },
    ...efforts.map((e) => ({ value: e, label: e })),
  ]
  return (
    <div className="flex flex-wrap gap-3">
      <Select
        items={models}
        value={form.model}
        onValueChange={(next: string | null) =>
          change({ model: next ?? "", effort: "" })
        }
      >
        <SelectTrigger aria-label="Model" className="min-w-48">
          <SelectValue placeholder="Server default" />
        </SelectTrigger>
        <SelectContent alignItemWithTrigger={false} align="start">
          {models.map((m) => (
            <SelectItem key={m.value} value={m.value}>
              {m.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {efforts.length === 0 ? null : (
        <Select
          items={effortItems}
          value={form.effort}
          onValueChange={(next: string | null) =>
            change({ effort: next ?? "" })
          }
        >
          <SelectTrigger aria-label="Effort" className="min-w-40">
            <SelectValue placeholder="Model default" />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false} align="start">
            {effortItems.map((e) => (
              <SelectItem key={e.value} value={e.value}>
                {e.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </div>
  )
}

type Props = {
  agent?: SavedAgent
  initial: FormState
  extras?: DraftExtras
  toggle?: ReactNode
}

export function SavedAgentForm({
  agent,
  initial,
  extras = noExtras,
  toggle,
}: Props) {
  const nameId = useId()
  const instructionsId = useId()
  const budgetId = useId()
  const monthlyId = useId()
  const nameErrorId = useId()
  const instructionsErrorId = useId()
  const budgetErrorId = useId()
  const monthlyErrorId = useId()
  const navigate = useNavigate()
  const create = useCreateSavedAgent()
  const update = useUpdateSavedAgent(agent?.id ?? "")
  const [form, setForm] = useState<FormState>(initial)
  const [triggers, setTriggers] = useState(extras.triggers)
  const [shown, setShown] = useState<string | null>(null)
  const [fieldProblem, setFieldProblem] = useState<FormProblem | null>(null)
  const pending = create.isPending || update.isPending

  const datasources = useQuery(datasourcesQuery()).data
  const folders = useQuery(foldersQuery()).data
  const tools = useQuery(savedAgentToolsQuery(agent?.id)).data
  const users = useQuery(usersQuery()).data
  const teams = useQuery(teamsQuery()).data

  const folderTitle = (id: string) =>
    folders?.find((f) => f.id === id)?.title ?? id
  const triggerProblem = triggerProblems(triggers, form.datasources)

  function change(patch: Partial<FormState>) {
    setForm((current) => ({ ...current, ...patch }))
    setShown(null)
    setFieldProblem(null)
  }

  function problemOf(field: FormField): string | null {
    return fieldProblem?.field === field ? fieldProblem.message : null
  }

  function submit(event: SubmitEvent) {
    event.preventDefault()
    if (pending) return
    const invalid = formProblem(form)
    if (invalid !== null) {
      if (invalid.field === null) setShown(invalid.message)
      else {
        setFieldProblem(invalid)
        focusFirstInvalid(event.currentTarget)
      }
      return
    }
    if (triggerProblems(triggers, form.datasources).some((p) => p !== null)) {
      setShown(
        "A trigger from your draft reads a datasource this agent does not read. Remove it or add the datasource."
      )
      return
    }
    const failed = (error: unknown) =>
      setShown(problemText(error, savedAgentProblems))
    if (agent === undefined) {
      create.mutate(createBody(form, { ...extras, triggers }), {
        onSuccess: (saved) =>
          void navigate({
            to: "/agents/saved/$savedAgentId",
            params: { savedAgentId: saved.id },
          }),
        onError: failed,
      })
      return
    }
    update.mutate(updateBody(form), {
      onSuccess: () =>
        void navigate({
          to: "/agents/saved/$savedAgentId",
          params: { savedAgentId: agent.id },
        }),
      onError: failed,
    })
  }

  return (
    <>
      <PageHeader
        title={agent === undefined ? "New agent" : `Edit ${agent.name}`}
        description="Nothing runs until you press Run now."
      />
      {toggle}
      <form onSubmit={submit} className="flex max-w-3xl flex-col gap-6">
        <div className="flex flex-col gap-1.5">
          <Label htmlFor={nameId} className="text-sm font-semibold">
            Name
          </Label>
          <Input
            id={nameId}
            autoComplete="off"
            value={form.name}
            onChange={(event) => change({ name: event.target.value })}
            {...invalidProps(nameErrorId, problemOf("name"))}
          />
          {problemOf("name") === null ? null : (
            <FieldError id={nameErrorId}>{problemOf("name")}</FieldError>
          )}
          <p className="text-xs text-muted-foreground">
            Its observation is named the same.
          </p>
        </div>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor={instructionsId} className="text-sm font-semibold">
            What to watch and when to report
          </Label>
          <Textarea
            id={instructionsId}
            rows={6}
            value={form.instructions}
            onChange={(event) => change({ instructions: event.target.value })}
            {...invalidProps(instructionsErrorId, problemOf("instructions"))}
          />
          {problemOf("instructions") === null ? null : (
            <FieldError id={instructionsErrorId}>
              {problemOf("instructions")}
            </FieldError>
          )}
          <p className="text-xs text-muted-foreground">
            The agent reads this before every run.
          </p>
        </div>
        <p className="text-[13px] text-muted-foreground">
          Acts as{" "}
          <span className="text-foreground">
            {agent === undefined ? "you" : agent.owner.name}
          </span>
          . The agent can never do more than its owner, and it stops if its
          owner loses access to its scope.
        </p>
        <Group
          title="Datasources"
          hint="What the agent may read. None selected means every datasource its owner can read."
        >
          <CheckList
            label="Datasources"
            choices={(datasources ?? []).map((d) => ({
              id: d.uid,
              label: d.name,
              note: d.type,
            }))}
            selected={form.datasources}
            onChange={(next) => change({ datasources: next })}
            empty="No datasources to pick from."
          />
        </Group>
        <Group
          title="Folders"
          hint="Whose dashboards and observations it may read. None selected means every folder its owner can read."
        >
          <CheckList
            label="Folders"
            choices={(folders ?? []).map((f) => ({ id: f.id, label: f.title }))}
            selected={form.folders}
            onChange={(next) => change({ folders: next })}
            empty="No folders to pick from."
          />
        </Group>
        <Group
          title="Tools"
          hint="The read tools a run may call, besides saving its finding. None selected means only that."
        >
          <CheckList
            label="Tools"
            choices={(tools ?? []).map((t) => ({
              id: t.name,
              label: t.name,
              note: t.description,
            }))}
            selected={form.tools}
            onChange={(next) => change({ tools: next })}
            empty="No tools to pick from."
          />
        </Group>
        <Group
          title="Tell"
          hint="People and teams the findings are for. This is kept and shown; nothing is sent yet."
        >
          <CheckList
            label="People"
            choices={(users ?? []).map((u) => ({
              id: u.id,
              label: u.name,
              note: u.email,
            }))}
            selected={form.tellUsers}
            onChange={(next) => change({ tellUsers: next })}
            empty="No people to pick from."
            kept={agent?.tell.users ?? []}
          />
          <CheckList
            label="Teams"
            choices={(teams ?? []).map((t) => ({ id: t.id, label: t.name }))}
            selected={form.tellTeams}
            onChange={(next) => change({ tellTeams: next })}
            empty="No teams to pick from."
            kept={agent?.tell.teams ?? []}
          />
        </Group>
        {triggers.length === 0 ? null : (
          <Group
            title="Wakes on"
            hint="From your draft. Remove any you do not want; they are saved with the agent, and you change the rest on its page."
          >
            <ul className="flex flex-col gap-2 text-[13px]">
              {triggers.map((trigger, index) => (
                <li
                  key={index}
                  className="flex items-start justify-between gap-2"
                >
                  <span className="flex flex-col">
                    <span>{triggerSentence(trigger, folderTitle)}</span>
                    {trigger.cooldown_seconds === undefined ? null : (
                      <span className="text-xs text-muted-foreground">
                        {cooldownText(trigger.cooldown_seconds)}
                      </span>
                    )}
                    {triggerProblem[index] === null ? null : (
                      <span className="text-xs text-destructive">
                        {triggerProblem[index]}
                      </span>
                    )}
                  </span>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    aria-label={`Remove trigger ${index + 1}`}
                    onClick={() => {
                      setTriggers((current) =>
                        current.filter((_, i) => i !== index)
                      )
                      setShown(null)
                    }}
                  >
                    Remove
                  </Button>
                </li>
              ))}
            </ul>
          </Group>
        )}
        <Group title="Model and effort">
          <ModelFields form={form} change={change} />
        </Group>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor={budgetId} className="text-sm font-semibold">
            Budget per run (USD)
          </Label>
          <Input
            id={budgetId}
            inputMode="decimal"
            autoComplete="off"
            className="w-32"
            value={form.budget}
            onChange={(event) => change({ budget: event.target.value })}
            {...invalidProps(budgetErrorId, problemOf("budget"))}
          />
          {problemOf("budget") === null ? null : (
            <FieldError id={budgetErrorId}>{problemOf("budget")}</FieldError>
          )}
        </div>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor={monthlyId} className="text-sm font-semibold">
            Budget per month (USD)
          </Label>
          <Input
            id={monthlyId}
            inputMode="decimal"
            autoComplete="off"
            className="w-32"
            value={form.monthlyBudget}
            onChange={(event) => change({ monthlyBudget: event.target.value })}
            {...invalidProps(monthlyErrorId, problemOf("monthlyBudget"))}
          />
          {problemOf("monthlyBudget") === null ? null : (
            <FieldError id={monthlyErrorId}>
              {problemOf("monthlyBudget")}
            </FieldError>
          )}
          <p className="text-xs text-muted-foreground">
            When the month&apos;s budget is spent, the agent pauses until the
            1st (UTC) or until someone raises it. The workspace&apos;s daily
            limit still applies.
          </p>
        </div>
        {shown === null ? null : (
          <Alert variant="destructive">
            <AlertDescription>{shown}</AlertDescription>
          </Alert>
        )}
        <div className="flex gap-2">
          <Button type="submit" disabled={pending} aria-busy={pending}>
            {pending ? (
              <LoaderCircleIcon
                aria-hidden="true"
                className="motion-safe:animate-spin"
              />
            ) : null}
            {agent === undefined ? "Save agent" : "Save changes"}
          </Button>
          {agent === undefined ? (
            <Link
              to="/agents"
              className={cn(buttonVariants({ variant: "outline" }))}
            >
              Cancel
            </Link>
          ) : (
            <Link
              to="/agents/saved/$savedAgentId"
              params={{ savedAgentId: agent.id }}
              className={cn(buttonVariants({ variant: "outline" }))}
            >
              Cancel
            </Link>
          )}
        </div>
      </form>
    </>
  )
}
