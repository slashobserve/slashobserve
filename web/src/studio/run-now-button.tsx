import { PlayIcon } from "lucide-react"
import { toast } from "sonner"

import { problemText } from "@/api/errors"
import { Button } from "@/components/ui/button"

import {
  savedAgentProblems,
  useRunSavedAgent,
  type SavedAgent,
} from "./queries"

type Props = {
  agent: Pick<SavedAgent, "id" | "name">
  size?: "sm" | "default"
}

export function RunNowButton({ agent, size = "sm" }: Props) {
  const run = useRunSavedAgent()
  return (
    <Button
      variant="outline"
      size={size}
      disabled={run.isPending}
      aria-label={`Run ${agent.name} now`}
      onClick={() =>
        run.mutate(agent.id, {
          onSuccess: () => toast.success(`Started a run of ${agent.name}`),
          onError: (error) =>
            toast.error(problemText(error, savedAgentProblems)),
        })
      }
    >
      <PlayIcon aria-hidden="true" />
      Run now
    </Button>
  )
}
