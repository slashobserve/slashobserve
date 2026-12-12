import type { ReactNode } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"

import { loadProblemText, problemText } from "@/api/errors"
import { Switch } from "@/components/ui/switch"
import {
  EnvChip,
  SettingsCard,
  SettingsProblem,
} from "@/settings/settings-card"
import {
  useSaveWorkspaceSettings,
  workspaceSettingsProblems,
  workspaceSettingsQuery,
  type SettingEntry,
  type WorkspaceSettings,
} from "@/settings/workspace-settings"

type SwitchKey = Extract<
  SettingEntry["key"],
  | "builtin_agent"
  | "private_chat_connected_agents"
  | "private_chat_service_accounts"
  | "private_chat_a2a_agents"
>

type SwitchState = {
  entry: SettingEntry | undefined
  on: boolean
  locked: boolean
  set: (on: boolean) => void
}

function withValue(
  settings: WorkspaceSettings | undefined,
  key: SwitchKey,
  on: boolean
): WorkspaceSettings | undefined {
  if (settings === undefined) return undefined
  return {
    ...settings,
    settings: settings.settings.map((entry) =>
      entry.key === key ? { ...entry, value: on ? "on" : "off" } : entry
    ),
  }
}

function useSettingSwitch(key: SwitchKey): SwitchState {
  const settings = useQuery(workspaceSettingsQuery())
  const save = useSaveWorkspaceSettings()
  const queryClient = useQueryClient()
  const entry = settings.data?.settings.find((one) => one.key === key)
  return {
    entry,
    on: entry?.value === "on",
    locked: entry?.source === "environment",
    set: (on) => {
      const queryKey = workspaceSettingsQuery().queryKey
      const before = queryClient.getQueryData(queryKey)
      void queryClient.cancelQueries({ queryKey })
      queryClient.setQueryData(queryKey, withValue(before, key, on))
      save.mutate(
        { name: null, settings: { [key]: on ? "on" : "off" } },
        {
          onError: (error) => {
            queryClient.setQueryData(queryKey, before)
            toast.error(problemText(error, workspaceSettingsProblems))
          },
        }
      )
    },
  }
}

function SwitchCard({
  title,
  children,
}: {
  title: string
  children: ReactNode
}) {
  const settings = useQuery(workspaceSettingsQuery())
  return (
    <SettingsCard title={title}>
      {settings.isError && settings.data === undefined ? (
        <SettingsProblem
          title="Could not load settings"
          detail={loadProblemText(settings.error)}
          retrying={settings.isFetching}
          onRetry={() => void settings.refetch()}
        />
      ) : (
        children
      )}
    </SettingsCard>
  )
}

function SwitchRow({
  label,
  state,
  note,
}: {
  label: string
  state: SwitchState
  note?: ReactNode
}) {
  return (
    <div className="flex min-h-11 items-center gap-4 border-t px-4 py-3.5">
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-1">
        <span className="text-sm font-medium">{label}</span>
        {note}
      </div>
      <Switch
        checked={state.on}
        disabled={state.entry === undefined || state.locked}
        aria-label={label}
        onCheckedChange={state.set}
      />
    </div>
  )
}

function builtinChip(entry: SettingEntry | undefined) {
  if (
    entry === undefined ||
    entry.source !== "environment" ||
    entry.environment === null
  ) {
    return null
  }
  const name = `${entry.environment}=${entry.value}`
  return entry.value === "on" ? (
    <EnvChip lead="Allowed by" name={name} />
  ) : (
    <EnvChip lead="Turned off by" name={name} />
  )
}

export function BuiltinAgentCard() {
  const state = useSettingSwitch("builtin_agent")
  const chip = builtinChip(state.entry)
  return (
    <SwitchCard title="Built-in agent">
      <SwitchRow label="Observer and saved agents" state={state} />
      {chip === null ? null : (
        <div className="flex flex-wrap items-center gap-2 border-t px-4 py-3.5">
          {chip}
        </div>
      )}
    </SwitchCard>
  )
}

function privateChatNote(state: SwitchState) {
  const { entry } = state
  if (!state.locked || entry === undefined || entry.environment === null) {
    return null
  }
  return <EnvChip name={`${entry.environment}=${entry.value}`} />
}

export function PrivateChatCard() {
  const connected = useSettingSwitch("private_chat_connected_agents")
  const accounts = useSettingSwitch("private_chat_service_accounts")
  const a2a = useSettingSwitch("private_chat_a2a_agents")
  return (
    <SwitchCard title="Who may answer a private chat">
      <SwitchRow
        label="Connected agents"
        state={connected}
        note={privateChatNote(connected)}
      />
      <SwitchRow
        label="Service accounts that take runs"
        state={accounts}
        note={privateChatNote(accounts)}
      />
      <SwitchRow label="A2A agents" state={a2a} note={privateChatNote(a2a)} />
    </SwitchCard>
  )
}
