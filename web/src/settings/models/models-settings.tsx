import { useRef, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import {
  LoaderCircleIcon,
  LockIcon,
  PlusIcon,
  RefreshCwIcon,
} from "lucide-react"
import { toast } from "sonner"

import { loadProblemText, problemText } from "@/api/errors"
import { useServerOffers } from "@/api/me"
import { Alert, AlertDescription } from "@/components/ui/alert"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { Switch } from "@/components/ui/switch"
import { EveryonesAgentsCard } from "@/connected-agents/connected-agents-card"
import { useAgentInfo } from "@/observe/queries"
import { ApiKeysCard } from "@/settings/api-keys-card"
import { dailySpendText, effortName, providerName } from "@/settings/format"
import {
  EnvChip,
  SettingsCard,
  SettingsProblem,
  SettingsRow,
} from "@/settings/settings-card"
import { SettingsSection } from "@/settings/settings-section"
import type { SettingsPanel } from "@/settings/sections"
import { WorkspaceSettingsForm } from "@/settings/workspace-section"
import {
  useSaveWorkspaceSettings,
  workspaceSettingsProblems,
  workspaceSettingsQuery,
} from "@/settings/workspace-settings"

import { FetchedModels } from "./fetched-models"
import { ProviderPanel } from "./provider-panel"
import { kindLabel, providerProblemText } from "./provider-problems"
import {
  modelProvidersQuery,
  useDeleteProvider,
  useRefreshModelLists,
  type ModelProvider,
  type ModelProviderList,
} from "./queries"

type Props = {
  panelOpen: boolean
  onPanel: (panel: SettingsPanel | null) => void
}

export function ModelsSettings(props: Props) {
  const builtinAgent = useServerOffers().builtin_agent
  return builtinAgent ? <AgentsAndModels {...props} /> : <AgentsOnly />
}

function BuiltinAgentCard() {
  const settings = useQuery(workspaceSettingsQuery())
  const save = useSaveWorkspaceSettings()
  const entry = settings.data?.settings.find(
    (one) => one.key === "builtin_agent"
  )
  const locked = entry?.source === "environment"
  const on = entry?.value === "on"
  return (
    <SettingsCard
      title="Built-in agent"
      hint="Observer and saved agents, for this workspace."
      action={
        locked && entry.environment !== null ? (
          <EnvChip name={`${entry.environment}=off`} />
        ) : null
      }
    >
      <SettingsRow label="Observer and saved agents">
        <Switch
          checked={on}
          disabled={entry === undefined || locked || save.isPending}
          aria-label="Observer and saved agents"
          onCheckedChange={(checked) =>
            save.mutate(
              {
                name: null,
                settings: { builtin_agent: checked ? "on" : "off" },
              },
              {
                onError: (error) =>
                  toast.error(problemText(error, workspaceSettingsProblems)),
              }
            )
          }
        />
      </SettingsRow>
    </SettingsCard>
  )
}

function AgentsOnly() {
  return (
    <SettingsSection
      title="Agents"
      description="Who may connect agents from outside the browser, and how long a run may take. The built-in agent is off, so it has no models or spend limits to set."
    >
      <BuiltinAgentCard />
      <WorkspaceSettingsForm part="runs" />
      <EveryonesAgentsCard />
      <ApiKeysCard />
    </SettingsSection>
  )
}

function AgentsAndModels({ panelOpen, onPanel }: Props) {
  const query = useQuery(modelProvidersQuery())
  const [editingId, setEditingId] = useState<string | null>(null)
  const addButton = useRef<HTMLButtonElement>(null)
  const editTrigger = useRef<HTMLElement | null>(null)
  const editing = query.data?.providers.find((one) => one.id === editingId)
  const addable = query.data?.environment != null

  return (
    <SettingsSection
      title="Agents and models"
      description="Where the agent's models come from, how much it may spend, and who may connect agents from outside the browser."
      action={
        <div className="flex flex-wrap gap-2">
          <RefreshButton disabled={!addable} />
          <Button
            ref={addButton}
            variant={panelOpen ? "outline" : "default"}
            className="narrow:h-11"
            disabled={!addable}
            focusableWhenDisabled
            onClick={() => {
              setEditingId(null)
              onPanel({ kind: "model-provider-add" })
            }}
          >
            <PlusIcon aria-hidden="true" />
            Add provider
          </Button>
        </div>
      }
    >
      <BuiltinAgentCard />
      {query.isError && query.data === undefined ? (
        <SettingsCard
          title="Providers"
          hint="Where the agent's models come from."
        >
          <SettingsProblem
            title="Could not load the model providers"
            detail={providerProblemText(query.error)}
            retrying={query.isFetching}
            onRetry={() => void query.refetch()}
          />
        </SettingsCard>
      ) : query.data === undefined ? (
        <SettingsCard
          title="Providers"
          hint="Where the agent's models come from."
        >
          <div className="border-t p-4">
            <Skeleton className="h-16 w-full" />
          </div>
        </SettingsCard>
      ) : (
        <>
          <EnvironmentCard environment={query.data.environment} />
          <ProvidersCard
            providers={query.data.providers}
            addable={addable}
            onEdit={(provider, trigger) => {
              editTrigger.current = trigger
              setEditingId(provider.id)
            }}
          />
        </>
      )}
      <WorkspaceSettingsForm part="agents" />
      <EveryonesAgentsCard />
      <ApiKeysCard />
      {editing === undefined ? null : (
        <ProviderPanel
          key={editing.id}
          provider={editing}
          onClose={() => setEditingId(null)}
          trigger={editTrigger}
        />
      )}
      {panelOpen && editing === undefined ? (
        <ProviderPanel onClose={() => onPanel(null)} trigger={addButton} />
      ) : null}
    </SettingsSection>
  )
}

function RefreshButton({ disabled }: { disabled: boolean }) {
  const refresh = useRefreshModelLists()
  return (
    <Button
      variant="outline"
      className="narrow:h-11"
      disabled={disabled || refresh.isPending}
      focusableWhenDisabled
      aria-busy={refresh.isPending}
      onClick={() =>
        refresh.mutate(undefined, {
          onSuccess: (lists) => {
            const all = [
              ...(lists.environment === null ? [] : [lists.environment]),
              ...lists.providers,
            ]
            const failed = all.filter(
              (provider) => provider.model_list.error !== null
            ).length
            if (failed === 0) {
              toast.success("Model lists refreshed")
            } else {
              toast.error(
                `${failed} of ${all.length} model ${all.length === 1 ? "list" : "lists"} could not be refreshed`
              )
            }
          },
          onError: (error) => toast.error(providerProblemText(error)),
        })
      }
    >
      {refresh.isPending ? (
        <LoaderCircleIcon
          aria-hidden="true"
          className="motion-safe:animate-spin"
        />
      ) : (
        <RefreshCwIcon aria-hidden="true" />
      )}
      Refresh models
    </Button>
  )
}

function EnvironmentCard({
  environment,
}: {
  environment: ModelProviderList["environment"]
}) {
  const hint = "Set by the server's environment; every workspace has it."
  if (environment === null) {
    return (
      <SettingsCard title="Server provider" hint={hint}>
        <p className="border-t px-4 py-3 text-13 text-muted-foreground">
          Not configured. Set SLASHOBSERVE_LLM_PROVIDER and restart. Providers
          can be added once it is set.
        </p>
      </SettingsCard>
    )
  }
  return (
    <SettingsCard title="Server provider" hint={hint}>
      <SettingsRow
        label="Provider"
        note={<EnvChip name="SLASHOBSERVE_LLM_PROVIDER" />}
      >
        {providerName(environment.provider)}
      </SettingsRow>
      <AgentRows />
      <SettingsRow
        label="Base URL"
        mono
        note={<EnvChip name="SLASHOBSERVE_LLM_BASE_URL" />}
      >
        {environment.host ?? "The provider's own address"}
      </SettingsRow>
      <SettingsRow
        label="Models"
        mono
        note={<EnvChip name="SLASHOBSERVE_LLM_MODELS" />}
      >
        {environment.typed_models.join(", ")}
      </SettingsRow>
      <SettingsRow label="Fetched models" block>
        <FetchedModels
          target="environment"
          list={environment.model_list}
          typed={environment.typed_models}
        />
      </SettingsRow>
    </SettingsCard>
  )
}

function AgentRows() {
  const query = useAgentInfo()
  const agent = query.data
  if (query.isError && agent === undefined) {
    return (
      <SettingsProblem
        title="Could not load the agent settings"
        detail={loadProblemText(query.error)}
        retrying={query.isFetching}
        onRetry={() => void query.refetch()}
      />
    )
  }
  const spend = agent === undefined ? null : dailySpendText(agent)
  return (
    <>
      <SettingsRow
        label="Default model"
        mono={agent?.model != null}
        note={<EnvChip name="SLASHOBSERVE_LLM_MODEL" />}
      >
        {agent ? (agent.model ?? "Not set") : <Skeleton className="h-4 w-32" />}
      </SettingsRow>
      <SettingsRow
        label="Effort"
        note={<EnvChip name="SLASHOBSERVE_LLM_EFFORT" />}
      >
        {agent === undefined ? (
          <Skeleton className="h-4 w-16" />
        ) : agent.available ? (
          effortName(agent.effort)
        ) : (
          "Not set"
        )}
      </SettingsRow>
      {spend === null ? null : (
        <SettingsRow label="Spent today">{spend}</SettingsRow>
      )}
    </>
  )
}

function ProvidersCard({
  providers,
  addable,
  onEdit,
}: {
  providers: ModelProvider[]
  addable: boolean
  onEdit: (provider: ModelProvider, trigger: HTMLElement | null) => void
}) {
  const remove = useDeleteProvider()
  const [removing, setRemoving] = useState<ModelProvider | null>(null)
  const buttons = useRef(new Map<string, HTMLButtonElement>())

  function changeOpen(open: boolean) {
    if (open || remove.isPending) return
    setRemoving(null)
    remove.reset()
  }

  function confirm() {
    if (removing === null) return
    const label = removing.label
    remove.mutateAsync(removing.id).then(
      () => {
        setRemoving(null)
        toast.success(`Removed ${label}`)
      },
      () => {}
    )
  }

  return (
    <SettingsCard
      title="Added providers"
      hint="Models of these providers are listed as provider/model."
    >
      {providers.length === 0 ? (
        <p className="border-t px-4 py-3 text-13 text-muted-foreground">
          {addable
            ? "No providers added yet."
            : "No providers added. The server needs a provider of its own first."}
        </p>
      ) : (
        <ul className="divide-y border-t">
          {providers.map((provider) => (
            <li
              key={provider.id}
              className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2 px-4 py-3"
            >
              <div className="flex min-w-0 flex-col gap-0.5">
                <span className="text-13 font-medium wrap-anywhere">
                  {provider.label}
                </span>
                <span className="text-xs text-muted-foreground">
                  {kindLabel(provider.kind)}
                  {provider.base_url === null ? "" : ` · ${provider.base_url}`}
                </span>
                {provider.models.length === 0 ? null : (
                  <span className="font-mono text-xs wrap-anywhere">
                    {provider.models.join(", ")}
                  </span>
                )}
                <span className="flex items-center gap-1 text-xs text-muted-foreground">
                  <LockIcon aria-hidden="true" className="size-3 flex-none" />
                  {provider.key_set ? "Key stored" : "No key"}
                </span>
                {provider.provisioned ? (
                  <span className="text-xs text-muted-foreground">
                    Set by the model providers file
                  </span>
                ) : null}
              </div>
              <div className="flex gap-2">
                <Button
                  ref={(button) => {
                    if (button === null) buttons.current.delete(provider.id)
                    else buttons.current.set(provider.id, button)
                  }}
                  variant="outline"
                  size="sm"
                  className="narrow:h-11"
                  disabled={provider.provisioned}
                  aria-label={`Edit ${provider.label}`}
                  onClick={() =>
                    onEdit(provider, buttons.current.get(provider.id) ?? null)
                  }
                >
                  Edit
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  className="narrow:h-11"
                  disabled={provider.provisioned}
                  aria-label={`Remove ${provider.label}`}
                  onClick={() => setRemoving(provider)}
                >
                  Remove
                </Button>
              </div>
              <div className="w-full">
                <FetchedModels
                  target={provider.id}
                  list={provider.model_list}
                  typed={provider.models}
                />
              </div>
            </li>
          ))}
        </ul>
      )}
      <AlertDialog open={removing !== null} onOpenChange={changeOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle className="wrap-anywhere">
              Remove {removing?.label}?
            </AlertDialogTitle>
            <AlertDialogDescription>
              The stored key is deleted, and so is its host on the Outbound
              access list unless something else uses it. A saved agent, a queued
              run or a queued chat turn that names one of its models stops the
              removal: change those first. Finished runs keep showing the model
              they ran on.
            </AlertDialogDescription>
          </AlertDialogHeader>
          {remove.isError ? (
            <Alert variant="destructive">
              <AlertDescription>
                {providerProblemText(remove.error)}
              </AlertDescription>
            </Alert>
          ) : null}
          <AlertDialogFooter>
            <AlertDialogCancel aria-disabled={remove.isPending}>
              Cancel
            </AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              disabled={remove.isPending}
              focusableWhenDisabled
              aria-busy={remove.isPending}
              onClick={confirm}
            >
              {remove.isPending ? (
                <LoaderCircleIcon
                  aria-hidden="true"
                  className="motion-safe:animate-spin"
                />
              ) : null}
              Remove provider
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </SettingsCard>
  )
}
