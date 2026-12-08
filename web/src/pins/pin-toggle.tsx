import { useQuery, useQueryClient } from "@tanstack/react-query"
import { PinIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { latestDashboardQuery } from "@/dashboards/queries"
import { cn } from "@/lib/utils"

import { usePinMutation, usePins } from "./queries"

export function PinToggle({ dashboardId }: { dashboardId: string }) {
  const queryClient = useQueryClient()
  const dashboard = useQuery(latestDashboardQuery(queryClient, dashboardId))
    .data?.dashboard
  const pins = usePins()
  const mutation = usePinMutation()
  const pinned = pins.data?.some((pin) => pin.id === dashboardId) ?? false
  const label = pinned ? "Unpin from sidebar" : "Pin to sidebar"

  return (
    <Button
      size="icon"
      aria-pressed={pinned}
      aria-label={label}
      title={label}
      disabled={dashboard === undefined || pins.data === undefined}
      onClick={() => {
        if (dashboard === undefined) return
        mutation.mutate({
          target: {
            id: dashboardId,
            title: dashboard.title,
            folder_id: dashboard.folder.id,
            folder_title: dashboard.folder.title,
          },
          pinned: !pinned,
        })
      }}
    >
      <PinIcon
        aria-hidden="true"
        className={cn("size-4", pinned && "fill-current")}
      />
    </Button>
  )
}
