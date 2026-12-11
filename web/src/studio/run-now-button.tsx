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
  iconOnly?: boolean
}

export function RunNowButton({ agent, iconOnly = false }: Props) {
  const run = useRunSavedAgent()
  return (
    <Button
      variant={iconOnly ? "ghost" : "outline"}
      size={iconOnly ? "icon-sm" : "default"}
      title={iconOnly ? "Run now" : undefined}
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
      {iconOnly ? null : "Run now"}
    </Button>
  )
}
