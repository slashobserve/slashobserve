import { useId, type ReactNode } from "react"
import { Link, useRouteContext } from "@tanstack/react-router"

import { buttonVariants } from "@/components/ui/button"
import { docsPageUrl } from "@/lib/docs"
import { roleAtLeast } from "@/lib/roles"
import { cn } from "@/lib/utils"

const linkClass = cn(buttonVariants({ variant: "outline", size: "sm" }))

function SetupRow({
  title,
  detail,
  action,
}: {
  title: string
  detail: string
  action: ReactNode
}) {
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-3.5 py-3">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="text-[13px] font-medium">{title}</span>
        <span className="text-[13px] text-muted-foreground">{detail}</span>
      </div>
      {action}
    </li>
  )
}

export function BenchSetup() {
  const { principal } = useRouteContext({ from: "/_authed" })
  const admin = principal.role === "admin"
  const editor = roleAtLeast(principal.role, "editor")
  const titleId = useId()
  return (
    <section
      aria-labelledby={titleId}
      className="flex flex-col rounded-card border"
    >
      <div className="flex flex-col gap-1 px-3.5 pt-3 pb-2.5">
        <h2 id={titleId} className="text-sm font-semibold">
          Nothing to observe yet
        </h2>
        <p className="text-[13px] text-muted-foreground">
          The agent answers only from your datasources, never from memory.
          Connect one and the scope above fills in.
        </p>
      </div>
      <ul className="flex flex-col divide-y border-t">
        <SetupRow
          title="Add a datasource"
          detail={
            admin
              ? "Prometheus, ClickHouse, Loki, Tempo, Jaeger, Elasticsearch or OpenSearch."
              : "Only an Admin can add one. Ask an Admin of this workspace."
          }
          action={
            admin ? (
              <Link to="/datasources" className={linkClass}>
                Add a datasource
              </Link>
            ) : null
          }
        />
        {editor ? (
          <SetupRow
            title="Import from Grafana"
            detail="Bring a dashboard; its datasources are matched by name once they are added."
            action={
              <Link to="/import" className={linkClass}>
                Import
              </Link>
            }
          />
        ) : null}
        <SetupRow
          title="Connect your own agent"
          detail="Claude Code, Cursor and others work through MCP, as you."
          action={
            <Link to="/agents" search={{ connect: "1" }} className={linkClass}>
              Connect an agent
            </Link>
          }
        />
      </ul>
      <p className="border-t px-3.5 py-2.5 text-xs text-muted-foreground">
        Trying it out? Run{" "}
        <code className="rounded-chip bg-muted px-1 py-px font-mono">
          make demo
        </code>{" "}
        for the Astronomy Shop with every datasource wired.{" "}
        <a
          href={docsPageUrl("operate/demo")}
          target="_blank"
          rel="noreferrer"
          className="underline underline-offset-2 hover:text-foreground"
        >
          Read about the demo
          <span className="sr-only"> (opens in a new tab)</span>
        </a>
      </p>
    </section>
  )
}
