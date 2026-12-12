import type { Answer } from "@/answers/queries"
import { SavedEvidence } from "@/bench/evidence-rail"
import type { ObserveRequest } from "@/observe/queries"

export function ThreadEvidence({ request }: { request: ObserveRequest }) {
  const finding: Answer | null = request.finding
  if (finding === null || finding.evidence.length === 0) return null
  return <SavedEvidence run={request} finding={finding} layout="panel" />
}
