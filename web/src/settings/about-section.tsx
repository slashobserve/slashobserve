import { useQuery } from "@tanstack/react-query"

import { loadProblemText } from "@/api/errors"
import { instanceQuery } from "@/api/instance"
import { Skeleton } from "@/components/ui/skeleton"

import {
  EnvChip,
  SettingsCard,
  SettingsProblem,
  SettingsRow,
} from "./settings-card"
import { SettingsSection } from "./settings-section"

function Pending() {
  return <Skeleton className="h-4 w-32" />
}

export function AboutSection() {
  return (
    <SettingsSection
      title="About this server"
      description="These values are read from the server's environment. Change them there and restart."
    >
      <ThisServerCard />
    </SettingsSection>
  )
}

function ThisServerCard() {
  const query = useQuery(instanceQuery())
  const hint = "Addresses clients use to reach it."

  if (query.isError && query.data === undefined) {
    return (
      <SettingsCard title="This server" hint={hint}>
        <SettingsProblem
          title="Could not load the server settings"
          detail={loadProblemText(query.error)}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      </SettingsCard>
    )
  }

  const instance = query.data
  return (
    <SettingsCard title="This server" hint={hint}>
      <SettingsRow
        label="Public URL"
        mono
        copy={instance?.public_url ?? null}
        note={<EnvChip name="SLASHOBSERVE_PUBLIC_URL" />}
      >
        {instance ? instance.public_url : <Pending />}
      </SettingsRow>
      <SettingsRow
        label="MCP URL"
        mono
        copy={instance?.mcp_url ?? null}
        note={
          <span className="text-xs text-muted-foreground">
            Public URL plus /mcp
          </span>
        }
      >
        {instance ? instance.mcp_url : <Pending />}
      </SettingsRow>
      <SettingsRow
        label="Version"
        mono
        note={<span className="text-xs text-muted-foreground">This build</span>}
      >
        {instance ? instance.version : <Pending />}
      </SettingsRow>
    </SettingsCard>
  )
}
