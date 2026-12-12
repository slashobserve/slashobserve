import { Link } from "@tanstack/react-router"

import { loadProblemText } from "@/api/errors"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { useClearHomeDashboard, useHomeDashboard } from "@/home/home-dashboard"
import { dashboardLink } from "@/lib/links"

import { SettingsCard, SettingsProblem, SettingsRow } from "./settings-card"
import { SettingsSection } from "./settings-section"

const unusable: Record<string, string> = {
  gone: "The dashboard was deleted",
  unreadable: "You can no longer view the dashboard",
} as const

function HomeDashboardCard() {
  const query = useHomeDashboard()
  const clear = useClearHomeDashboard()
  const home = query.data
  if (query.isError && home === undefined) {
    return (
      <SettingsCard title="Opens after sign-in">
        <SettingsProblem
          title="Could not load your home dashboard"
          detail={loadProblemText(query.error)}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      </SettingsCard>
    )
  }
  if (home === undefined) {
    return (
      <SettingsCard title="Opens after sign-in">
        <SettingsRow label="Dashboard">
          <Skeleton className="h-4 w-32" />
        </SettingsRow>
      </SettingsCard>
    )
  }
  return (
    <SettingsCard
      title="Opens after sign-in"
      action={
        home.status === "none" ? null : (
          <Button
            variant="outline"
            size="sm"
            disabled={clear.isPending}
            onClick={() => clear.mutate()}
          >
            Clear
          </Button>
        )
      }
    >
      <SettingsRow label="Dashboard">
        {home.status === "none" ? (
          <span className="text-muted-foreground">
            None chosen
          </span>
        ) : home.dashboard ? (
          <>
            <Link
              {...dashboardLink(home.dashboard.id, home.dashboard.title)}
              className="underline-offset-2 hover:underline"
            >
              {home.dashboard.title}
            </Link>
            <span className="text-muted-foreground">
              {" "}
              in {home.dashboard.folder_title}
            </span>
          </>
        ) : (
          <span className="text-muted-foreground">{unusable[home.status]}</span>
        )}
      </SettingsRow>
    </SettingsCard>
  )
}

export function HomeDashboardSection() {
  return (
    <SettingsSection title="Home dashboard">
      <HomeDashboardCard />
    </SettingsSection>
  )
}
