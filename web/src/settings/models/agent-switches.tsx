import type { ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { toast } from "sonner"

import { problemText } from "@/api/errors"
import { Switch } from "@/components/ui/switch"
import { EnvChip, SettingsCard } from "@/settings/settings-card"
import {
  useSaveWorkspaceSettings,
  workspaceSettingsProblems,
  workspaceSettingsQuery,
  type SettingEntry,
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
  pending: boolean
  set: (on: boolean) => void
}

function useSettingSwitch(key: SwitchKey): SwitchState {
  const settings = useQuery(workspaceSettingsQuery())
  const save = useSaveWorkspaceSettings()
  const entry = settings.data?.settings.find((one) => one.key === key)
  return {
    entry,
    on: entry?.value === "on",
    locked: entry?.source === "environment",
    pending: save.isPending,
    set: (on) =>
      save.mutate(
        { name: null, settings: { [key]: on ? "on" : "off" } },
        {
          onError: (error) =>
            toast.error(problemText(error, workspaceSettingsProblems)),
        }
      ),
  }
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
        disabled={state.entry === undefined || state.locked || state.pending}
        aria-label={label}
        onCheckedChange={state.set}
      />
    </div>
  )
}

export function BuiltinAgentCard() {
  const state = useSettingSwitch("builtin_agent")
  const { entry } = state
  return (
    <SettingsCard title="Built-in agent">
      <SwitchRow label="Observer and saved agents" state={state} />
      {entry === undefined || entry.environment === null ? null : (
        <div className="flex flex-wrap items-center gap-2 border-t px-4 py-3.5">
          {state.locked ? (
            <EnvChip
              lead="Turned off by"
              name={`${entry.environment}=${entry.value}`}
            />
          ) : (
            <EnvChip lead="Allowed by" name={`${entry.environment}=on`} />
          )}
        </div>
      )}
    </SettingsCard>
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
    <SettingsCard title="Who may answer a private chat">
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
    </SettingsCard>
  )
}
