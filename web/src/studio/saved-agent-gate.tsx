import type { ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"

import { ApiError, loadProblemText } from "@/api/errors"
import { LoadProblem } from "@/components/load-problem"
import { buttonVariants } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { cn } from "@/lib/utils"

import { savedAgentQuery, type SavedAgent } from "./queries"

function NotFound() {
  return (
    <div className="flex min-h-full flex-col items-center justify-center gap-4 text-center">
      <h1 className="text-2xl font-semibold">Saved agent not found</h1>
      <p className="text-sm text-muted-foreground">
        This saved agent does not exist or is not yours to see.
      </p>
      <Link to="/agents" className={cn(buttonVariants({ variant: "outline" }))}>
        Back to Agent Studio
      </Link>
    </div>
  )
}

export function SavedAgentGate({
  id,
  children,
}: {
  id: string
  children: (agent: SavedAgent) => ReactNode
}) {
  const query = useQuery(savedAgentQuery(id))
  const agent = query.data
  if (agent !== undefined) return children(agent)
  if (query.error instanceof ApiError && query.error.status === 404) {
    return <NotFound />
  }
  if (query.isError) {
    return (
      <LoadProblem
        title="Could not load this saved agent"
        detail={loadProblemText(query.error)}
        retrying={query.isFetching}
        onRetry={() => void query.refetch()}
      />
    )
  }
  return <Skeleton aria-busy="true" className="h-40 rounded-card" />
}
