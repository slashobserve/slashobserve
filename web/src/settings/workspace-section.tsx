import { useId, useState, type ReactNode, type SubmitEvent } from "react"
import { useQuery } from "@tanstack/react-query"
import { LoaderCircleIcon, LockIcon } from "lucide-react"
import { toast } from "sonner"

import { loadProblemText, problemText } from "@/api/errors"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Skeleton } from "@/components/ui/skeleton"

import { AllowedDomainsCard } from "./outbound-access-card"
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
  type FieldId,
  type Form,
  type WorkspaceSettings,
} from "./workspace-settings"

export function WorkspaceSection() {
  const query = useQuery(workspaceSettingsQuery())
  const workspace = query.data
  return (
    <SettingsSection
      title="Workspace"
      description={
        workspace === undefined
          ? "Changes here never touch another workspace."
          : `For ${workspace.name}. Changes here never touch another workspace.`
      }
    >
      {query.isError && workspace === undefined ? (
        <SettingsCard
          title="Workspace settings"
          hint="Name, agent limits and retention."
        >
          <SettingsProblem
            title="Could not load the workspace settings"
            detail={loadProblemText(query.error)}
            retrying={query.isFetching}
            onRetry={() => void query.refetch()}
          />
        </SettingsCard>
      ) : workspace === undefined ? (
        <SettingsCard
          title="Workspace settings"
          hint="Name, agent limits and retention."
        >
          <SettingsRow label="Name">
            <Skeleton className="h-4 w-32" />
          </SettingsRow>
        </SettingsCard>
      ) : (
        <SettingsForm key={workspace.id} workspace={workspace} />
      )}
      <AllowedDomainsCard />
    </SettingsSection>
  )
}

function EnvironmentNote({ name }: { name: string | null }) {
  return (
    <span className="inline-flex min-h-[22px] max-w-full flex-none items-center gap-1 rounded-chip bg-muted px-1.5 text-xs text-muted-foreground">
      <LockIcon aria-hidden="true" className="size-3 flex-none" />
      <span>Set by the server&apos;s environment</span>
      {name === null ? null : (
        <span className="font-mono break-all">{name}</span>
      )}
    </span>
  )
}

function SettingsForm({ workspace }: { workspace: WorkspaceSettings }) {
  const save = useSaveWorkspaceSettings()
  const [draft, setDraft] = useState<Form | null>(null)
  const [submitted, setSubmitted] = useState(false)
  const saved = formOf(workspace)
  const form = draft ?? saved
  const fields = fieldsOf(workspace)
  const problems = problemsOf(workspace, form)
  const change = changeOf(workspace, form)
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
    if (change === null || blocked) return
    save.mutate(change, {
      onSuccess: () => {
        setDraft(null)
        setSubmitted(false)
        toast.success("Saved the workspace settings")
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
      aria-label="Workspace settings"
      className="flex flex-col gap-4"
    >
      <SettingsCard
        title="Workspace"
        hint="What people see for this workspace."
      >
        {field("name", "Name")}
      </SettingsCard>
      <SettingsCard
        title="Agents"
        hint="Applies to the Observe Agent and every saved agent here. Leave a field empty for no limit."
      >
        {field("dailySpend", "Spend a day", {
          prefix: "$",
          inputMode: "decimal",
          placeholder: "No limit",
          hint: dailySpendHint(workspace),
        })}
        {field("runSpend", "Spend a run", {
          prefix: "$",
          inputMode: "decimal",
          placeholder: "No limit",
        })}
        {field("modelCalls", "Model calls an investigation may grow to", {
          inputMode: "numeric",
          placeholder: "Default",
        })}
        {field("runTimeout", "Run time limit", {
          suffix: "minutes",
          inputMode: "numeric",
          placeholder: "No limit",
        })}
      </SettingsCard>
      <SettingsCard
        title="Retention"
        hint="How long the workspace keeps what it records."
      >
        {field("retention", "Activity log", {
          suffix: "days",
          inputMode: "numeric",
        })}
        <SettingsRow label="Audit trail" note={<EnvironmentNote name={null} />}>
          Kept for as long as the server&apos;s environment says
        </SettingsRow>
      </SettingsCard>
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
  const note =
    environment !== null ? (
      <EnvironmentNote name={environment} />
    ) : hint ? (
      <span className="text-xs text-muted-foreground">{hint}</span>
    ) : undefined
  return (
    <SettingsRow label={label} note={note}>
      <span className="flex flex-col gap-1">
        <span className="flex max-w-[320px] items-center gap-2">
          {prefix === undefined ? null : (
            <span aria-hidden="true" className="text-muted-foreground">
              {prefix}
            </span>
          )}
          <Input
            aria-label={label}
            aria-invalid={problem === null ? undefined : true}
            aria-describedby={problem === null ? undefined : describedBy}
            value={value}
            disabled={locked}
            inputMode={inputMode}
            placeholder={placeholder}
            autoComplete="off"
            onChange={(event) => onChange(event.target.value)}
          />
          {suffix === undefined ? null : (
            <span className="text-muted-foreground">{suffix}</span>
          )}
        </span>
        {problem === null ? null : (
          <span
            id={describedBy}
            role="alert"
            className="text-xs text-destructive"
          >
            {problem}
          </span>
        )}
      </span>
    </SettingsRow>
  )
}
