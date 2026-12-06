import { useState } from "react"

import { ApiError, loadProblemText } from "@/api/errors"
import { LoadProblem } from "@/components/load-problem"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"

import { computerText, loopbackUrl } from "./loopback"
import {
  useAnswerCLILogin,
  useCLILoginRequest,
  type CLIAnswer,
  type CLILoginRequest,
} from "./queries"

const unopenableText =
  "SlashObserve got an address back that this page will not open. Run observe login --browser again."

function isGone(error: unknown): boolean {
  return error instanceof ApiError && error.status === 404
}

function isOtherBrowser(error: unknown): boolean {
  return error instanceof ApiError && error.code === "browser_mismatch"
}

export function CLILoginPage({ requestId }: { requestId: string }) {
  const request = useCLILoginRequest(requestId)
  const answer = useAnswerCLILogin(requestId)
  const [unopenable, setUnopenable] = useState(false)

  function respond(choice: CLIAnswer) {
    setUnopenable(false)
    answer.mutate(choice, {
      onSuccess: (redirectTo) => {
        const target = loopbackUrl(redirectTo)
        if (target === null) setUnopenable(true)
        else window.location.assign(target)
      },
    })
  }

  return (
    <main className="flex flex-1 flex-col items-center justify-center p-6">
      <div className="w-full max-w-[480px] rounded-card border bg-background p-6">
        {isOtherBrowser(request.error) || isOtherBrowser(answer.error) ? (
          <OtherBrowser />
        ) : isGone(request.error) || isGone(answer.error) ? (
          <Gone />
        ) : request.isError ? (
          <LoadProblem
            title="Could not load this sign-in"
            detail={loadProblemText(request.error)}
            retrying={request.isFetching}
            onRetry={() => void request.refetch()}
          />
        ) : request.isPending ? (
          <Pending />
        ) : (
          <Ask
            request={request.data}
            busy={answer.isPending || answer.isSuccess}
            answered={answer.isSuccess && !unopenable ? answer.variables : null}
            problem={unopenable ? unopenableText : null}
            error={answer.error}
            onAnswer={respond}
          />
        )}
      </div>
    </main>
  )
}

function Gone() {
  return (
    <div className="flex flex-col gap-2">
      <h1 className="text-lg font-semibold tracking-tight">
        This sign-in is no longer open
      </h1>
      <p className="text-sm text-muted-foreground">
        It expired or was already answered. Run observe login --browser again.
      </p>
    </div>
  )
}

function OtherBrowser() {
  return (
    <div className="flex flex-col gap-2">
      <h1 className="text-lg font-semibold tracking-tight">
        This sign-in was started in another browser
      </h1>
      <p className="text-sm text-muted-foreground">
        Only the browser the CLI opened can allow it. If someone sent you this
        link, do not allow it. To sign your own CLI in, run observe login
        --browser and answer in the browser it opens.
      </p>
    </div>
  )
}

function Pending() {
  return (
    <div
      className="flex flex-col gap-3"
      role="status"
      aria-label="Loading sign-in"
    >
      <Skeleton className="h-6 w-3/4" />
      <Skeleton className="h-4 w-full" />
      <Skeleton className="h-4 w-5/6" />
    </div>
  )
}

type AskProps = {
  request: CLILoginRequest
  busy: boolean
  answered: CLIAnswer | null
  problem: string | null
  error: unknown
  onAnswer: (choice: CLIAnswer) => void
}

function Ask({ request, busy, answered, problem, error, onAnswer }: AskProps) {
  const { person } = request
  return (
    <div className="flex flex-col gap-4">
      <h1 className="text-lg font-semibold tracking-tight wrap-anywhere">
        Sign in the observe CLI
      </h1>
      <div className="flex flex-col gap-2 text-sm wrap-anywhere">
        <p>
          {`Allow the observe CLI on ${computerText(request.label)} to act as you, ${person.name} (${person.email})?`}
        </p>
        <p>
          It can manage workspaces, their members and install Admins as you, and
          nothing else. Agents keep using service-account keys.
        </p>
        <p>{`After you answer, your browser returns to ${request.redirect_host}.`}</p>
      </div>
      <Alert>
        <AlertDescription>
          Allow only a sign-in you just started yourself with observe login
          --browser: any program on this computer can start one under any name.
        </AlertDescription>
      </Alert>
      {problem !== null || (error !== null && error !== undefined) ? (
        <Alert variant="destructive">
          <AlertDescription>
            {problem ?? loadProblemText(error)}
          </AlertDescription>
        </Alert>
      ) : null}
      <div className="flex justify-end gap-2">
        <Button
          variant="outline"
          disabled={busy}
          onClick={() => onAnswer("deny")}
        >
          Cancel
        </Button>
        <Button disabled={busy} onClick={() => onAnswer("approve")}>
          Allow
        </Button>
      </div>
      {answered === null ? null : (
        <p role="status" className="text-xs text-muted-foreground">
          {answered === "approve"
            ? "Allowed. Return to your terminal."
            : "Cancelled. Return to your terminal."}
        </p>
      )}
    </div>
  )
}
