import { useQuery } from "@tanstack/react-query"

import { ApiError, loadProblemText } from "@/api/errors"
import { LoadProblem } from "@/components/load-problem"
import { PageHeader } from "@/components/page-header"
import { Skeleton } from "@/components/ui/skeleton"

import { formOf } from "./form-state"
import { savedAgentQuery } from "./queries"
import { SavedAgentForm } from "./saved-agent-form"

export function EditSavedAgentPage({ id }: { id: string }) {
  const query = useQuery(savedAgentQuery(id))
  const agent = query.data
  if (agent === undefined) {
    if (query.isError) {
      const gone = query.error instanceof ApiError && query.error.status === 404
      return (
        <LoadProblem
          title={
            gone ? "Saved agent not found" : "Could not load this saved agent"
          }
          detail={
            gone
              ? "It does not exist or is not yours to see."
              : loadProblemText(query.error)
          }
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      )
    }
    return <Skeleton aria-busy="true" className="h-40 rounded-card" />
  }
  return (
    <>
      <PageHeader title={`Edit ${agent.name}`} />
      <SavedAgentForm agent={agent} initial={formOf(agent)} />
    </>
  )
}
