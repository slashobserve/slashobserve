import { Link, useMatch, useNavigate } from "@tanstack/react-router"
import { useState } from "react"
import { toast } from "sonner"

import { sentence } from "@/api/errors"
import { StatusIcon } from "@/components/status-label"
import { useOnDashboard } from "@/dashboards/use-on-dashboard"
import { Button, buttonVariants } from "@/components/ui/button"
import { roleAtLeast } from "@/lib/roles"
import { cn } from "@/lib/utils"
import {
  describeSubmitError,
  useRetryRequest,
  type ObserveRequest,
} from "@/observe/queries"
import { dashboardLink } from "@/lib/links"
import { MoreCallsButton, ResumeButton } from "@/observe/request-actions"
import {
  requestOrigin,
  type OriginFields,
  type RequestOrigin,
} from "@/observe/request-origin"

import { failureAdminLink, failureText } from "./failure-text"

export function RetryButton({
  busy,
  onClick,
  children,
}: {
  busy: boolean
  onClick: () => void
  children: string
}) {
  return (
    <Button
      variant="outline"
      size="sm"
      className="text-foreground"
      disabled={busy}
      aria-busy={busy}
      onClick={onClick}
    >
      {children}
    </Button>
  )
}

export function OpenDashboardLink({
  dashboardId,
  title,
  variant,
}: {
  dashboardId: string
  title?: string | undefined
  variant: "primary" | "outline"
}) {
  const onDashboard = useOnDashboard(dashboardId)
  if (onDashboard) return null
  return (
    <Link
      {...dashboardLink(dashboardId, title)}
      className={cn(
        buttonVariants(
          variant === "primary" ? {} : { variant: "outline", size: "sm" }
        )
      )}
    >
      Open dashboard
    </Link>
  )
}

type FailedRequest = OriginFields &
  Pick<
    ObserveRequest,
    | "id"
    | "dashboard_id"
    | "error"
    | "failure_code"
    | "continues_id"
    | "continued_by"
    | "retried_by"
    | "build"
    | "build_saved_at"
    | "allowed_actions"
  >

export type RunOpens = "chat" | "build"

function newRunPage(
  request: OriginFields & Pick<ObserveRequest, "dashboard_id">,
  opens: RunOpens
): "/b/$requestId" | "/c/$requestId" | null {
  const origin = requestOrigin(request)
  if (origin === "observe") {
    return opens === "build" ? "/b/$requestId" : "/c/$requestId"
  }
  if (origin === "investigate" && request.dashboard_id === null) {
    return "/c/$requestId"
  }
  return null
}

export function useOpenNewRun(
  request: OriginFields & Pick<ObserveRequest, "dashboard_id">,
  onRevised: (request: ObserveRequest) => void,
  opens: RunOpens = "chat"
): (next: ObserveRequest) => Promise<void> {
  const navigate = useNavigate()
  const page = newRunPage(request, opens)
  return async (next) => {
    if (page !== null) {
      await navigate({
        to: page,
        params: { requestId: next.id },
        replace: true,
      })
    } else {
      onRevised(next)
    }
  }
}

function NextRunNote({
  origin,
  runId,
  children,
}: {
  origin: RequestOrigin
  runId: string | null
  children: string
}) {
  if (runId === null) return null
  return origin === "observe" ? (
    <Link
      to="/c/$requestId"
      params={{ requestId: runId }}
      className="rounded-sm text-foreground underline outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      {children}
    </Link>
  ) : (
    <span className="text-muted-foreground">{children}</span>
  )
}

function builtNothing(request: FailedRequest): boolean {
  return (
    request.build === null &&
    request.build_saved_at === null &&
    request.dashboard_id === null &&
    request.continues_id === null &&
    request.continued_by === null
  )
}

function failureHeading(request: FailedRequest): string {
  const origin = requestOrigin(request)
  switch (origin) {
    case "observe":
      return request.intent === "ask" && builtNothing(request)
        ? "The question could not be answered"
        : "The dashboard could not be built"
    case "investigate":
      return "The question could not be answered"
    default:
      return "The dashboard could not be updated"
  }
}

export function TurnFailure({
  request,
  onRetried,
  opensRunsIn = "chat",
}: {
  request: FailedRequest
  onRetried: (request: ObserveRequest) => void
  opensRunsIn?: RunOpens
}) {
  const retryRequest = useRetryRequest(request.id)
  const openNewRun = useOpenNewRun(request, onRetried, opensRunsIn)
  const buildLeft =
    request.allowed_actions.includes("continue") ||
    request.allowed_actions.includes("keep_build")
  const explained = failureText(request.failure_code, buildLeft)
  const role = useMatch({ from: "/_authed", shouldThrow: false })?.context
    .principal.role
  const adminLink = failureAdminLink(
    request.failure_code,
    role !== undefined && roleAtLeast(role, "admin")
  )
  const detail = request.error === null ? null : sentence(request.error)
  const detailRepeatsMeaning =
    explained !== null &&
    detail?.toLowerCase() === explained.meaning.toLowerCase()
  const [retrying, setRetrying] = useState(false)
  const canResume = request.allowed_actions.includes("resume")
  const canContinue =
    request.kind === "investigate" &&
    request.allowed_actions.includes("continue")
  const canRetry =
    request.allowed_actions.includes("retry") && !canResume && !canContinue
  const followedUp =
    request.continued_by !== null || request.retried_by !== null
  const stopped = request.failure_code === "canceled"
  const onDashboard = useOnDashboard(request.dashboard_id ?? "")
  const dashboardToOpen =
    request.dashboard_id !== null && !onDashboard ? request.dashboard_id : null

  async function retry() {
    setRetrying(true)
    try {
      await openNewRun(await retryRequest.mutateAsync())
    } catch (cause) {
      toast.error(describeSubmitError(cause).message)
    } finally {
      setRetrying(false)
    }
  }

  return (
    <div
      role={stopped ? "status" : "alert"}
      className="flex items-start gap-2.5 rounded-card border px-3.5 py-3 text-[13px]"
    >
      {stopped ? null : (
        <span className="flex h-[1.45em] items-center">
          <StatusIcon tone="critical" />
        </span>
      )}
      <div className="flex min-w-0 flex-1 flex-col gap-2.5">
        <div className="flex flex-col gap-0.5">
          {stopped ? (
            <p className="font-semibold">You stopped this run</p>
          ) : (
            <>
              <p className="font-semibold">{failureHeading(request)}</p>
              <p className="wrap-anywhere text-muted-foreground">
                {explained?.meaning ??
                  sentence(request.error ?? "The request failed")}
              </p>
              {explained !== null &&
              detail !== null &&
              !detailRepeatsMeaning ? (
                <p className="wrap-anywhere text-muted-foreground">{detail}</p>
              ) : null}
            </>
          )}
          {explained !== null ? <p>{explained.next}</p> : null}
          {adminLink === null ? null : (
            <Link
              to={adminLink.to}
              hash={adminLink.hash}
              className="w-fit font-medium underline underline-offset-2"
            >
              {adminLink.label}
            </Link>
          )}
        </div>
        {followedUp ||
        canRetry ||
        canResume ||
        canContinue ||
        dashboardToOpen !== null ? (
          <div className="flex flex-wrap items-center gap-2">
            <NextRunNote
              origin={requestOrigin(request)}
              runId={request.continued_by}
            >
              Continued in a new run
            </NextRunNote>
            <NextRunNote
              origin={requestOrigin(request)}
              runId={request.retried_by}
            >
              Tried again in a new run
            </NextRunNote>
            {canResume ? (
              <ResumeButton
                request={request}
                onResumed={(next) => void openNewRun(next)}
              />
            ) : null}
            {canContinue ? (
              <MoreCallsButton
                request={request}
                onContinued={(next) => void openNewRun(next)}
              />
            ) : null}
            {canRetry ? (
              <RetryButton busy={retrying} onClick={() => void retry()}>
                Try again
              </RetryButton>
            ) : null}
            {dashboardToOpen !== null ? (
              <OpenDashboardLink
                dashboardId={dashboardToOpen}
                variant="outline"
              />
            ) : null}
          </div>
        ) : null}
      </div>
    </div>
  )
}

export function Stalled({
  message,
  retrying,
  onRetry,
}: {
  message: string
  retrying: boolean
  onRetry: () => void
}) {
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-3 text-[13px] text-destructive"
    >
      <p className="min-w-0 wrap-anywhere">
        Progress stopped updating. {sentence(message)}
      </p>
      <RetryButton busy={retrying} onClick={onRetry}>
        Retry
      </RetryButton>
    </div>
  )
}
