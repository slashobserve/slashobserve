import { createRef } from "react"
import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import type { Annotation } from "@/annotations/queries"
import type { Message, Thread } from "@/comments/thread-queries"
import type { Answer } from "@/answers/queries"
import type { VersionMeta } from "@/history/use-version-history"
import type { ProposalSummary } from "@/proposals/queries"
import type { RequestSummary } from "@/observe/queries"
import type { Revision } from "@/revisions/queries"
import type { Dashboard } from "@/spec"
import { fixture, type Partially } from "@/test/api-fixtures"
import { problem, serveApi, type Routes } from "@/test/api-routes"
import { me, renderAuthed } from "@/test/authed-render"

import { ActivityFeed } from "./activity-feed"
import { useActivityStore } from "./activity-store"

const today = new Date()
const at = (minutes: number) =>
  new Date(today.getTime() - minutes * 60_000).toISOString()

const specJson = {
  specVersion: "0",
  title: "Checkout",
  panels: [
    {
      id: "p1",
      type: "stat",
      title: "Errors",
      gridPos: { x: 0, y: 0, w: 6, h: 4 },
      datasource: "ch",
      queries: [{ query: "SELECT 1" }],
    },
    {
      id: "p2",
      type: "stat",
      title: "",
      gridPos: { x: 6, y: 0, w: 6, h: 4 },
      datasource: "ch",
      queries: [{ query: "SELECT 2" }],
    },
  ],
}

const spec = specJson as Dashboard

const author = { kind: "user" as const, id: "u2", name: "Grace" }
const mine = { kind: "user" as const, id: me.id, name: me.name }
const actor = {
  ...author,
  label: "Grace",
  origin: null,
  client: null,
  run_id: null,
}

function dashboard(
  permissions: Partial<{ comment: boolean; edit: boolean }> = {},
  extra: { provisioned?: boolean; managed_by?: "file" | "workspace" } = {}
) {
  return fixture(componentSchemas.DashboardWithVersion, {
    dashboard: {
      id: "d1",
      title: "Checkout",
      folder: { id: "f1", title: "Payments", general: false, personal: false },
      permissions: {
        comment: true,
        edit: true,
        manage: false,
        create: false,
        ...permissions,
      },
      provisioned: extra.provisioned ?? false,
      managed_by: extra.managed_by ?? "workspace",
    },
    version: {
      version: 5,
      spec: specJson,
      unverified: {
        panels: [
          { panel_id: "p1", issues: [{ message: "no data" }] },
          { panel_id: "gone", issues: [] },
        ],
        variables: [],
      },
    },
  })
}

function thread(partial: Partially<Thread>): Thread {
  return fixture(componentSchemas.Thread, {
    id: "t1",
    target: { kind: "dashboard", id: "d1" },
    dashboard_id: "d1",
    unread: false,
    status: "open",
    panel_id: null,
    revision: null,
    agent: null,
    agent_off: false,
    allowed_actions: ["reply", "resolve"],
    anchor: null,
    block_id: null,
    created_at: at(50),
    ...partial,
  })
}

function message(partial: Partially<Message>): Message {
  return fixture(componentSchemas.Message, {
    id: "m1",
    thread_id: "t1",
    body: "Errors look high",
    actor,
    created_at: at(50),
    edited_at: null,
    reply_to: null,
    block_id: null,
    mentions: [],
    ...partial,
  })
}

function revision(partial: Partially<Revision>): Revision {
  return fixture(componentSchemas.Revision, {
    id: "r1",
    dashboard_id: "d1",
    comment_id: null,
    panel_id: null,
    base_version: 3,
    prompt: "Add a latency panel",
    status: "succeeded",
    result_kind: "version",
    result_version: null,
    error: null,
    redacted: false,
    requested_by: author,
    created_at: at(40),
    started_at: at(40),
    finished_at: at(38),
    ...partial,
  })
}

function version(n: number, partial: Partially<VersionMeta> = {}): VersionMeta {
  return fixture(componentSchemas.VersionMeta, {
    version: n,
    summary: `Change ${String(n)}`,
    actor,
    author,
    agent_request_id: null,
    merged_proposal_id: null,
    created_at: at(30 - n),
    ...partial,
  })
}

function proposal(partial: Partially<ProposalSummary>): ProposalSummary {
  return fixture(componentSchemas.ProposalSummary, {
    id: "pr1",
    dashboard_id: "d1",
    state: "open",
    title: "Tidy the layout",
    actor: { ...actor, name: "Lin", label: "Lin" },
    closed_by: null,
    merged_version: null,
    created_at: at(20),
    ...partial,
  })
}

const annotationEntry: Annotation = fixture(componentSchemas.Annotation, {
  id: "a1",
  dashboard_id: "d1",
  panel_id: "p1",
  text: "Deploy 42",
  tags: ["deploy", "api"],
  created_by: null,
  created_by_name: null,
  actor: null,
  created_at: at(10),
})

const finding: Answer = fixture(componentSchemas.Finding, {
  id: "f1",
  created_at: at(5),
  annotation_id: null,
})

const importRecord = fixture(componentSchemas.ImportRecord, {
  dashboard_id: "d1",
  created_at: at(60),
  actor,
  created_by: author,
  report: {
    counts: {
      total: 3,
      imported: 1,
      partial: 0,
      placeholder: 0,
      unverified: 2,
    },
    panels: [
      {
        panel_id: "p9",
        title: "Old panel",
        status: "partial",
        reasons: ["Uses a transform"],
      },
    ],
    notes: [],
  },
})

function routes(overrides: Routes = {}): Routes {
  return {
    "GET /dashboards/d1": dashboard(),
    "GET /dashboards/d1/revisions": { revisions: [], next_cursor: null },
    "GET /dashboards/d1/versions": { versions: [], next_cursor: null },
    "GET /agent": fixture(componentSchemas.AgentInfo, { available: true }),
    "GET /imports": { imports: [], next_cursor: null },
    "GET /activity": { activity: [], next_cursor: null },
    "GET /annotations": { annotations: [], next_cursor: null },
    "GET /dashboards/d1/proposals": { proposals: [], next_cursor: null },
    "GET /observe": { requests: [], next_cursor: null, summary: null },
    "GET /threads": {
      threads: [],
      messages: [],
      next_cursor: null,
      can_comment: true,
    },
    "GET /mentionable": { people: [] },
    ...overrides,
  }
}

type FeedProps = Partial<Parameters<typeof ActivityFeed>[0]>

function renderFeed(props: FeedProps = {}) {
  const onScopeChange = vi.fn()
  const onSelectPanel = vi.fn()
  const composerRef = createRef<HTMLTextAreaElement>()
  const view = renderAuthed(
    <ActivityFeed
      dashboardId="d1"
      apiId="d1"
      spec={spec}
      pinned={false}
      layoutEditing={false}
      madeBy={null}
      scopePanelId={null}
      onScopeChange={onScopeChange}
      onSelectPanel={onSelectPanel}
      back={undefined}
      composerRef={composerRef}
      {...props}
    />,
    { path: "/d/$dashboardId/{-$slug}", url: "/d/d1" }
  )
  return { ...view, onScopeChange, onSelectPanel, composerRef }
}

afterEach(() => {
  vi.unstubAllGlobals()
  useActivityStore.setState({ drafts: {}, targets: {}, chats: {} })
})

describe("ActivityFeed", () => {
  it("names the person and the client of an annotation made over MCP", async () => {
    serveApi(
      routes({
        "GET /annotations": {
          annotations: [
            {
              ...annotationEntry,
              created_by: "u1",
              created_by_name: "Ada",
              actor: fixture(componentSchemas.Actor, {
                kind: "user",
                id: "u1",
                name: "Ada",
                label: "Ada",
                origin: "mcp",
                client: "Cursor",
                run_id: null,
                acting_for: { kind: "user", id: "u1", name: "Ada" },
                agent: { kind: "mcp", name: "Cursor", client: "Cursor" },
              }),
            },
          ],
          next_cursor: null,
        },
      })
    )
    renderFeed()
    const list = await screen.findByRole("list", { name: "Activity" })
    await within(list).findByText("Deploy 42")
    expect(
      within(list).getByRole("button", { name: /^Ada\s*,\s*Via Cursor$/ })
    ).toBeInTheDocument()
  })

  it("lists comments, requests, versions, proposals, annotations, findings and the import in time order", async () => {
    serveApi(
      routes({
        "GET /threads": {
          threads: [thread({})],
          messages: [message({})],
          next_cursor: null,
          can_comment: true,
        },
        "GET /dashboards/d1/revisions": {
          revisions: [
            revision({ result_version: 4, panel_id: "p1" }),
            revision({
              id: "r2",
              status: "failed",
              error: "datasource timed out",
              panel_id: "gone",
              created_at: at(39),
            }),
            revision({
              id: "r3",
              status: "succeeded",
              result_kind: "none",
              redacted: true,
              created_at: at(38),
            }),
          ],
          next_cursor: null,
        },
        "GET /dashboards/d1/versions": {
          versions: [
            version(4, { merged_proposal_id: "pr2", agent_request_id: "r1" }),
          ],
          next_cursor: null,
        },
        "GET /dashboards/d1/proposals": ({ url }: Request) =>
          new URL(url).searchParams.get("state") === "merged"
            ? {
                proposals: [
                  proposal({
                    id: "pr2",
                    state: "merged",
                    closed_by: { kind: "user", id: "u1", name: "Ada" },
                  }),
                ],
                next_cursor: null,
              }
            : { proposals: [proposal({})], next_cursor: null },
        "GET /annotations": {
          annotations: [annotationEntry],
          next_cursor: null,
        },
        "GET /activity": {
          activity: [
            fixture(componentSchemas.ActivityEvent, {
              type: "finding.created",
              target: { kind: "finding", id: "row-f1" },
              dashboard_id: "d1",
              data: { agent_request_id: finding.id },
            }),
          ],
          next_cursor: null,
        },
        [`GET /observe/${finding.id}/answer`]: fixture(
          componentSchemas.FindingEnvelope,
          { finding }
        ),
        "GET /imports": {
          imports: [fixture(componentSchemas.ImportMeta, {})],
          next_cursor: null,
        },
        "GET /dashboards/d1/import": importRecord,
      })
    )
    const { onSelectPanel, user } = renderFeed()
    const list = await screen.findByRole("list", { name: "Activity" })
    await within(list).findByText("Deploy 42")
    await within(list).findByText("1 imported, 2 unverified", { exact: false })
    const items = within(list)
      .getAllByRole("listitem")
      .filter((item) => !item.hasAttribute("data-day"))
    expect(items[0]).toHaveTextContent("imported this dashboard from Grafana")
    expect(within(list).getByText("Errors look high")).toBeInTheDocument()
    expect(within(list).getByText("Saved as version 4")).toBeInTheDocument()
    expect(
      within(list).getByText("asked the agent on a removed panel")
    ).toBeInTheDocument()
    expect(
      within(list).getByText(
        "The agent could not finish: datasource timed out."
      )
    ).toBeInTheDocument()
    expect(
      within(list).getByText("Asked in a private chat")
    ).toBeInTheDocument()
    expect(
      within(list).getByText("Finished, nothing changed")
    ).toBeInTheDocument()
    expect(
      within(list).getByText("Proposed by Lin, merged by Ada")
    ).toBeInTheDocument()
    expect(
      within(list).getByRole("link", {
        name: "Agent run details for version 4, opens in a new tab",
      })
    ).toHaveAttribute("href", "/c/r1")
    expect(within(list).getByText("Tidy the layout")).toBeInTheDocument()
    expect(within(list).getByText("deploy, api")).toBeInTheDocument()
    expect(within(list).getByText("Someone")).toBeInTheDocument()
    expect(within(list).getAllByText(/^Took /).length).toBeGreaterThan(0)

    await user.click(
      within(list).getAllByRole("button", { name: "Errors" })[0]!
    )
    expect(onSelectPanel).toHaveBeenCalledWith("p1")

    expect(within(list).getByText("no data")).toBeInTheDocument()
    expect(within(list).getByText("gone")).toBeInTheDocument()
    const report = within(list).getByRole("button", { name: "Show the report" })
    await user.click(report)
    expect(within(list).getByText("Old panel")).toBeVisible()
    expect(within(list).getByText("Uses a transform")).toBeInTheDocument()
    await user.click(
      within(list).getByRole("button", { name: "Hide the report" })
    )
    expect(within(list).queryByText("Old panel")).not.toBeInTheDocument()
  })

  it("drafts a fix for an unverified panel aimed at that panel", async () => {
    serveApi(
      routes({
        "GET /imports": {
          imports: [fixture(componentSchemas.ImportMeta, {})],
          next_cursor: null,
        },
        "GET /dashboards/d1/import": importRecord,
      })
    )
    const { user, onScopeChange } = renderFeed()
    const fix = await screen.findAllByRole("button", {
      name: "Ask the agent to fix",
    })
    await user.click(fix[0]!)
    expect(useActivityStore.getState().drafts.d1).toContain(
      'Fix the unverified panel "Errors" (p1).'
    )
    expect(useActivityStore.getState().targets.d1).toBe("p1")
    expect(onScopeChange).toHaveBeenCalledWith(null)
    await waitFor(() =>
      expect(screen.getByRole("combobox", { name: "On" })).toHaveTextContent(
        "Errors"
      )
    )
  })

  it("shows only the unverified panels of the panel in scope", async () => {
    serveApi(
      routes({
        "GET /imports": {
          imports: [fixture(componentSchemas.ImportMeta, {})],
          next_cursor: null,
        },
        "GET /dashboards/d1/import": {
          ...importRecord,
          report: {
            ...importRecord.report,
            counts: { ...importRecord.report.counts, unverified: 1 },
          },
        },
        "GET /dashboards/d1": {
          ...dashboard(),
          version: {
            ...dashboard().version,
            unverified: { panels: [], variables: [] },
          },
        },
      })
    )
    renderFeed()
    expect(
      await screen.findByText("No panel is unverified in the latest version.")
    ).toBeInTheDocument()
  })

  it("filters what it shows and scopes to a panel", async () => {
    serveApi(
      routes({
        "GET /threads": {
          threads: [
            thread({}),
            thread({ id: "t2", status: "resolved", created_at: at(45) }),
          ],
          messages: [
            message({}),
            message({ id: "m2", thread_id: "t2", body: "Already fixed" }),
          ],
          next_cursor: null,
          can_comment: true,
        },
      })
    )
    const { user, onScopeChange } = renderFeed()
    await screen.findByText("Already fixed")
    await user.click(screen.getByRole("combobox", { name: "Show" }))
    await user.click(
      await screen.findByRole("option", { name: "Open comments" })
    )
    await waitFor(() =>
      expect(screen.queryByText("Already fixed")).not.toBeInTheDocument()
    )
    expect(screen.getByText("Errors look high")).toBeInTheDocument()
    await user.click(screen.getByRole("combobox", { name: "Show" }))
    await user.click(
      await screen.findByRole("option", { name: "Changes only" })
    )
    expect(
      await screen.findByText("No activity matches these filters.")
    ).toBeInTheDocument()

    await user.click(screen.getByRole("combobox", { name: "Panel" }))
    await user.click(
      await screen.findByRole("option", { name: "Untitled panel" })
    )
    expect(onScopeChange).toHaveBeenLastCalledWith("p2")
    await user.click(screen.getByRole("combobox", { name: "Panel" }))
    await user.click(await screen.findByRole("option", { name: "All panels" }))
    expect(onScopeChange).toHaveBeenLastCalledWith(null)
  })

  it("aims the composer at a panel and back at the whole dashboard", async () => {
    serveApi(routes())
    const { user } = renderFeed()
    expect(await screen.findByText("No activity yet.")).toBeInTheDocument()
    const on = await screen.findByRole("combobox", { name: "On" })
    await user.click(on)
    await user.click(await screen.findByRole("option", { name: "Errors" }))
    expect(useActivityStore.getState().targets.d1).toBe("p1")
    await user.click(on)
    await user.click(
      await screen.findByRole("option", { name: "The whole dashboard" })
    )
    expect(useActivityStore.getState().targets.d1).toBeNull()
  })

  it("forgets a stored target whose panel is gone", async () => {
    serveApi(routes())
    useActivityStore.getState().setTarget("d1", "removed")
    renderFeed()
    await waitFor(() =>
      expect(useActivityStore.getState().targets.d1).toBeNull()
    )
  })

  it("replies in a thread and leaves it again", async () => {
    serveApi(
      routes({
        "GET /threads": {
          threads: [thread({ panel_id: "p1" })],
          messages: [message({})],
          next_cursor: null,
          can_comment: true,
        },
      })
    )
    const { user, composerRef } = renderFeed()
    await user.click(await screen.findByRole("button", { name: "Reply" }))
    expect(
      await screen.findByPlaceholderText("Reply in this thread")
    ).toBeInTheDocument()
    expect(screen.getByText("Replying in Errors")).toBeInTheDocument()
    await waitFor(() => expect(composerRef.current).toHaveFocus())
    await user.click(screen.getByRole("button", { name: /Remove Replying in/ }))
    expect(
      screen.getByPlaceholderText("Comment, or type @ to ask the agent")
    ).toBeInTheDocument()
  })

  it.each([
    [
      { comment: false, edit: false },
      {},
      "To comment, ask the people who manage this folder",
    ],
    [
      { comment: true, edit: false },
      {},
      "You can view and comment in Payments.",
    ],
    [
      { comment: true, edit: false },
      { provisioned: true },
      "Duplicate it from the dashboard menu",
    ],
    [
      { comment: true, edit: true },
      { managed_by: "file" as const },
      "comes from a file on the server",
    ],
  ])("explains what %j may do", async (permissions, extra, note) => {
    serveApi(routes({ "GET /dashboards/d1": dashboard(permissions, extra) }))
    renderFeed()
    expect(await screen.findByText(note, { exact: false })).toBeInTheDocument()
  })

  it("hands open comments to an outside agent when no model is connected", async () => {
    serveApi(
      routes({
        "GET /agent": fixture(componentSchemas.AgentInfo, { available: false }),
      })
    )
    renderFeed({ madeBy: "made by Cursor" })
    const note = await screen.findByRole("region", {
      name: "Waiting for Cursor",
    })
    expect(note).toHaveTextContent("observe comments list d1")
    expect(
      within(note).getByRole("button", { name: "Copy prompt" })
    ).toBeInTheDocument()
    expect(
      screen.getByPlaceholderText("Comment for team and Claude Code")
    ).toBeInTheDocument()
  })

  it("retries when the comments cannot load", async () => {
    let fail = true
    serveApi(
      routes({
        "GET /threads": () =>
          fail
            ? problem(500, "internal")
            : {
                threads: [],
                messages: [],
                next_cursor: null,
                can_comment: true,
              },
      })
    )
    const { user } = renderFeed()
    const alert = await screen.findByRole("alert", {}, { timeout: 4000 })
    expect(alert).toHaveTextContent("Could not load activity.")
    fail = false
    await user.click(within(alert).getByRole("button", { name: "Retry" }))
    expect(await screen.findByText("No activity yet.")).toBeInTheDocument()
  })

  it("shows more saved answers on request and leaves out one that is gone", async () => {
    const saved = (id: string) =>
      fixture(componentSchemas.ActivityEvent, {
        type: "finding.created",
        target: { kind: "finding", id },
        dashboard_id: "d1",
        data: { agent_request_id: id },
        created_at: at(5),
      })
    const answered = (id: string, summary: string) =>
      fixture(componentSchemas.FindingEnvelope, {
        finding: {
          ...finding,
          id,
          root_cause: { component: "checkout", kind: "deploy", summary },
          created_at: at(5),
        },
      })
    serveApi(
      routes({
        "GET /activity": ({ url }: Request) =>
          new URL(url).searchParams.get("cursor") === null
            ? { activity: [saved("a1")], next_cursor: "c2" }
            : { activity: [saved("a2"), saved("a3")], next_cursor: null },
        "GET /observe/a1/answer": answered("a1", "First cause"),
        "GET /observe/a2/answer": problem(404, "not_found"),
        "GET /observe/a3/answer": answered("a3", "Third cause"),
      })
    )
    const { user } = renderFeed()
    const list = await screen.findByRole("list", { name: "Activity" })
    expect(await within(list).findByText("First cause")).toBeInTheDocument()
    expect(within(list).queryByText("Third cause")).not.toBeInTheDocument()
    await user.click(await screen.findByRole("button", { name: "Show more" }))
    expect(await within(list).findByText("Third cause")).toBeInTheDocument()
    expect(within(list).getByText("First cause")).toBeInTheDocument()
    expect(
      screen.queryByRole("button", { name: "Show more" })
    ).not.toBeInTheDocument()
  })

  it("shows no answer older than the newest version page edge until Show more", async () => {
    const answered = (id: string, minutes: number) => ({
      row: fixture(componentSchemas.ActivityEvent, {
        type: "finding.created",
        target: { kind: "finding", id },
        dashboard_id: "d1",
        data: { agent_request_id: id },
        created_at: at(minutes),
      }),
      answer: fixture(componentSchemas.FindingEnvelope, {
        finding: {
          ...finding,
          id,
          root_cause: {
            component: "checkout",
            kind: "deploy",
            summary: `Cause of ${id}`,
          },
          created_at: at(minutes),
        },
      }),
    })
    const [a1, a2, a3] = [
      answered("a1", 5),
      answered("a2", 15),
      answered("a3", 100),
    ] as const
    serveApi(
      routes({
        "GET /dashboards/d1/versions": ({ url }: Request) =>
          new URL(url).searchParams.get("cursor") === null
            ? {
                versions: [
                  version(5, { created_at: at(10) }),
                  version(4, { created_at: at(20) }),
                ],
                next_cursor: "c2",
              }
            : {
                versions: [version(3, { created_at: at(200) })],
                next_cursor: null,
              },
        "GET /activity": {
          activity: [a1.row, a2.row, a3.row],
          next_cursor: null,
        },
        "GET /observe/a1/answer": a1.answer,
        "GET /observe/a2/answer": a2.answer,
        "GET /observe/a3/answer": a3.answer,
      })
    )
    const { user } = renderFeed()
    const list = await screen.findByRole("list", { name: "Activity" })
    expect(await within(list).findByText("Cause of a2")).toBeInTheDocument()
    expect(within(list).getByText("Cause of a1")).toBeInTheDocument()
    expect(within(list).queryByText("Cause of a3")).not.toBeInTheDocument()
    await user.click(await screen.findByRole("button", { name: "Show more" }))
    expect(await within(list).findByText("Cause of a3")).toBeInTheDocument()
    expect(within(list).getByText("Version 3")).toBeInTheDocument()
  })

  it("loads older versions on request and reports a failure", async () => {
    let older = "ok"
    const { calls } = serveApi(
      routes({
        "GET /dashboards/d1/versions": ({ url }: Request) => {
          const cursor = new URL(url).searchParams.get("cursor")
          if (cursor === null) {
            return { versions: [version(5)], next_cursor: "c2" }
          }
          if (older === "fail") return problem(500, "internal", "Server broke")
          return { versions: [version(4)], next_cursor: "c3" }
        },
      })
    )
    const { user } = renderFeed()
    const load = await screen.findByRole("button", {
      name: "Show more",
    })
    await user.click(load)
    const link = await screen.findByText("Version 4")
    await waitFor(() => expect(link.closest("a")).toHaveFocus())
    older = "fail"
    await user.click(load)
    expect(
      await screen.findByText(/Could not load more activity/)
    ).toBeInTheDocument()
    expect(calls("GET", "/dashboards/d1/versions").length).toBeGreaterThan(2)
  })
})

describe("running requests", () => {
  function request(partial: Partially<RequestSummary>): RequestSummary {
    return fixture(componentSchemas.RequestSummary, {
      id: "i1",
      kind: "investigate",
      status: "running",
      state: "running",
      dashboard_id: "d1",
      panel_id: null,
      created_at: at(3),
      started_at: at(3),
      requested_by: mine,
      ...partial,
    })
  }

  function detail(partial: object) {
    return {
      request: fixture(componentSchemas.AgentRequest, {
        id: "i1",
        status: "running",
        state: "running",
        prompt: "Why are errors high?",
        redacted: false,
        requested_by: mine,
        build: null,
        chat_id: "chat1",
        steps: [],
        live_text: null,
        started_at: at(3),
        allowed_actions: ["cancel"],
        ...partial,
      }),
    }
  }

  it.each([
    [{}, "Starting"],
    [
      {
        steps: [
          fixture(componentSchemas.AgentStep, {
            attempt: 1,
            at: at(2),
            phase: "query",
            message: "Querying errors",
          }),
        ],
      },
      "Querying errors, step 1",
    ],
  ])("shows the agent's progress", async (partial, text) => {
    serveApi(
      routes({
        "GET /observe": {
          requests: [request({})],
          next_cursor: null,
          summary: null,
        },
        "GET /observe/i1": detail(partial),
      })
    )
    renderFeed()
    expect(await screen.findByText(text)).toBeInTheDocument()
    expect(screen.getByText("is working on it")).toBeInTheDocument()
    expect(
      screen.getByRole("link", { name: /of the running agent request/ })
    ).toHaveAttribute("href", "/c/i1")
  })

  it("opens the chat of the requester's own build", async () => {
    serveApi(
      routes({
        "GET /dashboards/d1/revisions": {
          revisions: [
            revision({ id: "i1", status: "queued", requested_by: mine }),
          ],
          next_cursor: null,
        },
        "GET /observe/i1": detail({
          status: "queued",
          state: "queued",
          queue_position: 2,
          build: fixture(componentSchemas.AgentBuildProgress, {}),
        }),
      })
    )
    const { user, router } = renderFeed()
    const open = await screen.findByRole("link", { name: "Open chat" })
    expect(screen.getByText("Sent to the agent")).toBeInTheDocument()
    await user.click(open)
    expect(router.state.location.search).toMatchObject({
      tab: "chat",
      chat: "chat1",
    })
  })

  it("links a request that ended in a proposal to it", async () => {
    serveApi(
      routes({
        "GET /dashboards/d1/revisions": {
          revisions: [revision({ result_kind: "proposal" })],
          next_cursor: null,
        },
        "GET /dashboards/d1/proposals": ({ url }: Request) =>
          new URL(url).searchParams.get("run_id") === "r1"
            ? {
                proposals: [proposal({ state: "merged", merged_version: 6 })],
                next_cursor: null,
              }
            : { proposals: [], next_cursor: null },
      })
    )
    renderFeed()
    const link = await screen.findByText("Proposal merged as version 6")
    expect(link.closest("a")).toHaveAttribute("href", "/proposals/pr1")
  })
})
