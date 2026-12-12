import { useInfiniteQuery } from "@tanstack/react-query"

import { savedAgentRunThreadsQuery, type RunThread } from "./queries"

export function useRunThreads(agentId: string) {
  const query = useInfiniteQuery(savedAgentRunThreadsQuery(agentId, "all"))
  const threads: RunThread[] = (query.data?.pages ?? []).flatMap(
    (page) => page.threads
  )
  return { query, threads }
}
