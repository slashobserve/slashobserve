import {
  useId,
  useState,
  type ChangeEvent,
  type ReactNode,
  type SubmitEvent,
} from "react"
import { useQuery } from "@tanstack/react-query"
import { LoaderCircleIcon, LockIcon } from "lucide-react"
import { toast } from "sonner"

import { loadProblemText, problemText } from "@/api/errors"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  FieldError,
  focusFirstInvalid,
  invalidProps,
} from "@/components/ui/field-error"
import { Input } from "@/components/ui/input"
import { Skeleton } from "@/components/ui/skeleton"
import { UnitInput } from "@/components/ui/unit-input"

import { SettingsCard, SettingsProblem, SettingsRow } from "./settings-card"
import { SettingsSection } from "./settings-section"
import {
  changeOf,
  dailySpendHint,
  fieldsOf,
  formOf,
  problemsOf,
  useSaveWorkspaceSettings,
  workspaceSettingsProblems,
  workspaceSettingsQuery,
  partFields,
  type FieldId,
  type Form,
  type FormPart,
  type WorkspaceSettings,
} from "./workspace-settings"

const partCard: Record<FormPart, { title: string; hint: string }> = {
  general: { title: "Workspace", hint: "Name and retention." },
  agents: { title: "Limits", hint: "Spend, model calls and run time." },
  runs: { title: "Limits", hint: "Run time." },
}

export function GeneralSection() {
  const workspace = useQuery(workspaceSettingsQuery()).data
  return (
    <SettingsSection
      title="General"
      description={
        workspace === undefined
          ? "Changes here never touch another workspace."
          : `For ${workspace.name}. Changes here never touch another workspace.`
      }
    >
      <WorkspaceSettingsForm part="general" />
    </SettingsSection>
  )
}

export function WorkspaceSettingsForm({ part }: { part: FormPart }) {
  const query = useQuery(workspaceSettingsQuery())
  const workspace = query.data
  const card = partCard[part]
  if (query.isError && workspace === undefined) {
    return (
      <SettingsCard title={card.title} hint={card.hint}>
        <SettingsProblem
          title="Could not load the workspace settings"
          detail={loadProblemText(query.error)}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      </SettingsCard>
    )
  }
  if (workspace === undefined) {
    return (
      <SettingsCard title={card.title} hint={card.hint}>
        <SettingsRow label="Loading">
          <Skeleton className="h-4 w-32" />
        </SettingsRow>
      </SettingsCard>
    )
  }
  return <SettingsForm key={workspace.id} workspace={workspace} part={part} />
}

function EnvironmentNote({ name }: { name: string | null }) {
  return (
    <Badge className="h-auto min-h-6 max-w-full">
      <LockIcon aria-hidden="true" className="flex-none" />
      <span>Set by the server&apos;s environment</span>
      {name === null ? null : (
        <span className="font-mono break-all">{name}</span>
      )}
    </Badge>
  )
}

function SettingsForm({
  workspace,
  part,
}: {
  workspace: WorkspaceSettings
  part: FormPart
}) {
  const save = useSaveWorkspaceSettings()
  const [draft, setDraft] = useState<Form | null>(null)
  const [submitted, setSubmitted] = useState(false)
  const saved = formOf(workspace)
  const form = draft ?? saved
  const fields = fieldsOf(workspace)
  const problems = problemsOf(workspace, form, partFields[part])
  const change = changeOf(workspace, form, partFields[part])
  const blocked = Object.keys(problems).length > 0

  function edit(id: FieldId, value: string) {
    setDraft({ ...form, [id]: value })
  }

  function discard() {
    setDraft(null)
    setSubmitted(false)
  }

  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault()
    setSubmitted(true)
    if (blocked) {
      focusFirstInvalid(event.currentTarget)
      return
    }
    if (change === null) return
    save.mutate(change, {
      onSuccess: () => {
        setDraft(null)
        setSubmitted(false)
        toast.success(
          part === "general"
            ? "Saved the workspace settings"
            : "Saved the agent limits"
        )
      },
      onError: (error) =>
        toast.error(problemText(error, workspaceSettingsProblems)),
    })
  }

  const field = (
    id: FieldId,
    label: string,
    options: {
      prefix?: string
      suffix?: string
      placeholder?: string
      hint?: string | null
      inputMode?: "numeric" | "decimal"
    } = {}
  ): ReactNode => (
    <FieldRow
      key={id}
      id={id}
      label={label}
      value={form[id]}
      locked={fields[id].locked}
      environment={fields[id].environment}
      problem={submitted || draft !== null ? (problems[id] ?? null) : null}
      onChange={(value) => edit(id, value)}
      {...options}
    />
  )

  return (
    <form
      onSubmit={submit}
      noValidate
      aria-label={
        part === "general"
          ? "Workspace settings"
          : part === "agents"
            ? "Agent limits"
            : "Run limits"
      }
      className="flex flex-col gap-4"
    >
      {part === "general" ? (
        <>
          <SettingsCard
            title="Workspace"
            hint="What people see for this workspace."
          >
            {field("name", "Name")}
          </SettingsCard>
          <SettingsCard
            title="Retention"
            hint="How long the workspace keeps what it records."
          >
            {field("retention", "Activity log", {
              suffix: "days",
              inputMode: "numeric",
            })}
            <SettingsRow
              label="Audit trail"
              note={<EnvironmentNote name={null} />}
            >
              Kept for as long as the server&apos;s environment says
            </SettingsRow>
          </SettingsCard>
        </>
      ) : (
        <SettingsCard
          title="Limits"
          hint={
            part === "agents"
              ? "Applies to Observer and every saved agent here. Leave a field empty for no limit."
              : "Applies to every run an agent takes here, whichever agent takes it. Leave the field empty for no limit."
          }
        >
          {part === "agents"
            ? field("dailySpend", "Spend a day", {
                prefix: "$",
                inputMode: "decimal",
                placeholder: "No limit",
                hint: dailySpendHint(workspace),
              })
            : null}
          {part === "agents"
            ? field("runSpend", "Spend a run", {
                prefix: "$",
                inputMode: "decimal",
                placeholder: "No limit",
              })
            : null}
          {part === "agents"
            ? field("modelCalls", "Model calls an investigation may grow to", {
                inputMode: "numeric",
                placeholder: "Default",
              })
            : null}
          {field("runTimeout", "Run time limit", {
            suffix: "minutes",
            inputMode: "numeric",
            placeholder: "No limit",
          })}
        </SettingsCard>
      )}
      <div className="flex justify-end gap-2">
        <Button
          type="button"
          variant="outline"
          onClick={discard}
          disabled={draft === null || save.isPending}
        >
          Discard
        </Button>
        <Button
          type="submit"
          aria-busy={save.isPending}
          disabled={change === null || save.isPending}
        >
          {save.isPending ? (
            <LoaderCircleIcon
              aria-hidden="true"
              className="motion-safe:animate-spin"
            />
          ) : null}
          Save changes
        </Button>
      </div>
    </form>
  )
}

function FieldRow({
  id,
  label,
  value,
  locked,
  environment,
  problem,
  prefix,
  suffix,
  placeholder,
  hint,
  inputMode,
  onChange,
}: {
  id: FieldId
  label: string
  value: string
  locked: boolean
  environment: string | null
  problem: string | null
  prefix?: string
  suffix?: string
  placeholder?: string
  hint?: string | null
  inputMode?: "numeric" | "decimal"
  onChange: (value: string) => void
}) {
  const base = useId()
  const describedBy = `${base}-${id}`
  const control = {
    "aria-label": label,
    ...invalidProps(describedBy, problem),
    value,
    disabled: locked,
    inputMode,
    placeholder,
    autoComplete: "off",
    onChange: (event: ChangeEvent<HTMLInputElement>) =>
      onChange(event.target.value),
  }
  const note =
    environment !== null ? (
      <EnvironmentNote name={environment} />
    ) : hint ? (
      <span className="text-xs text-muted-foreground">{hint}</span>
    ) : undefined
  return (
    <SettingsRow label={label} note={note}>
      <div className="flex max-w-[320px] flex-col gap-1">
        {prefix === undefined && suffix === undefined ? (
          <Input {...control} />
        ) : (
          <UnitInput prefix={prefix} suffix={suffix} {...control} />
        )}
        {problem === null ? null : (
          <FieldError id={describedBy}>{problem}</FieldError>
        )}
      </div>
    </SettingsRow>
  )
}
