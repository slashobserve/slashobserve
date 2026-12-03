import { describe, expect, test } from "bun:test"
import { configureLog } from "../src/log"
import type { AgentSettings, RunBrief } from "../src/protocol"
import { runLoop } from "../src/run"
import { stepRouted } from "../src/runstate"
import type {
  Session,
  SessionFactory,
  Start,
  ToolResult,
  ToolSpec,
} from "../src/session/types"
import { FakeClaim, claimed, factory, meta, reply } from "./harness"

configureLog("error")

const idle = { heartbeatMs: 60_000, textFlushMs: 60_000 }
const investigatePrompt = "What is the p95 latency of checkout?"

function structured(
  mode: string,
  prompt: string,
  investigation: boolean
): RunBrief {
  return {
    request: {
      mode,
      source: "ask",
      prompt,
      panel_id: null,
      from: null,
      to: null,
      time_zone: null,
      zone: null,
      as_of: null,
      continue_note: null,
      thread_context: null,
      continues: false,
      attempt: 1,
      investigation,
      observations: [],
      pointer: {
        anchor: null,
        block_id: null,
        observation_id: null,
        thread_ask: false,
      },
      datasource_uids: [],
      services: [],
    },
    current: null,
    build: null,
    datasources: [
      {
        uid: "prom",
        type: "prometheus",
        name: "Prometheus",
        spans: "",
        healthy: true,
        everyone: true,
      },
    ],
    withheld: false,
    guide: { text: "THE GUIDE", schema: {} },
    draft: null,
  }
}

const specs: ToolSpec[] = [
  "list_metrics",
  "query_range",
  "read_series",
  "list_services",
  "save_finding",
].map((name) => ({ name, description: "", inputSchema: {}, readOnly: true }))

type Seen = { starts: Start[]; tools: string[][]; results: ToolResult[][] }

function watching(): { factory: SessionFactory; seen: Seen } {
  const seen: Seen = { starts: [], tools: [], results: [] }
  const watched: SessionFactory = async (settings, start, signal) => {
    seen.starts.push(start)
    const session = await factory(settings, start, signal)
    const wrapped: Session = {
      next: (results, io) => {
        seen.tools.push(io.tools.map((t) => t.name))
        seen.results.push(results ?? [])
        return session.next(results, io)
      },
      compact: (c) => session.compact(c),
    }
    return wrapped
  }
  return { factory: watched, seen }
}

function investigation(agent: Partial<AgentSettings> = {}) {
  const claim = new FakeClaim()
  claim.tools.specs = specs
  claim.brief = () => ({
    brief: structured("investigate", investigatePrompt, true),
  })
  claim.tools.handler = (call) =>
    Promise.resolve(
      call.name === "save_finding"
        ? reply({ meta: meta("finding") })
        : reply({ content: '{"result":[]}' })
    )
  const run = claimed(investigatePrompt, {
    kind: "investigate",
    agent: {
      brief_sweep: true,
      loop: true,
      grounding: "enforce",
      default_calls: 30,
      task_calls: { measure: 16 },
      ...agent,
    },
  })
  return { claim, run }
}

describe("a harness investigation", () => {
  test("is routed and swept before its tools are listed, and its task narrows them", async () => {
    const { claim, run } = investigation()
    const order: string[] = []
    const list = claim.tools.listTools.bind(claim.tools)
    claim.tools.listTools = async () => {
      order.push("list")
      return list()
    }
    const report = claim.report
    claim.report = (input, nth) => {
      order.push(input.task === undefined ? "report" : `report ${input.task}`)
      return report(input, nth)
    }
    const { factory: watched, seen } = watching()
    await runLoop(claim, run, watched, new AbortController().signal, idle)

    expect(order.slice(0, 2)).toEqual(["report measure", "list"])
    const steps = claim.reports.flatMap((r) => r.steps ?? [])
    expect(steps[0]).toEqual({
      phase: "discover",
      status: "ok",
      message: stepRouted("measure"),
    })
    expect(steps[0]?.message).toBe(
      "Routed the question to the measure task type"
    )
    expect(steps[1]?.message).toStartWith(
      "Swept the datasources before the first model call: "
    )
    const sweepCalls = claim.tools.calls.filter((c) => c.hints?.sweep)
    expect(sweepCalls.length).toBeGreaterThan(0)
    expect(sweepCalls.every((c) => c.turn === undefined)).toBe(true)
    expect(seen.tools[0]).not.toContain("read_series")
    expect(seen.tools[0]).toContain("query_range")
    expect(seen.starts[0]?.system).toContain("# Authoring guide\nTHE GUIDE")
    expect(seen.starts[0]?.userMessage).toContain(
      "<request>\n" + investigatePrompt + "\n</request>"
    )
  })

  test("replays an identical read with the Go step text and note", async () => {
    const { claim, run } = investigation({ brief_sweep: false })
    const { factory: watched, seen } = watching()
    await runLoop(claim, run, watched, new AbortController().signal, idle)
    const reads = claim.tools.calls.filter((c) => c.name === "list_metrics")
    expect(reads).toHaveLength(2)
    expect(reads[0]?.hints).toBeUndefined()
    expect(reads[1]?.hints).toEqual({
      step: "Reused the result of an identical call",
    })
    expect(seen.results[2]?.[0]?.content).toContain(
      "<note>This is the result of the same earlier call. A third identical call is refused.</note>"
    )
  })

  test("sends an ungrounded finding back once, then saves it with what it could not back", async () => {
    const { claim, run } = investigation({ brief_sweep: false })
    await runLoop(claim, run, factory, new AbortController().signal, idle)
    const saves = claim.tools.calls.filter((c) => c.name === "save_finding")
    expect(saves).toHaveLength(1)
    expect(saves[0]?.args["markdown"]).toBe(
      "Checkout p95 latency is 2.1 s over the hour."
    )
    expect(saves[0]?.args["unverified"]).toEqual([
      { kind: "figure", text: "2.1 s" },
    ])
    expect(saves[0]?.args["reads_refused"]).toBe(0)
    const steps = claim.reports.flatMap((r) => r.steps ?? [])
    expect(
      steps.some(
        (s) =>
          s.tool === "save_finding" &&
          s.status === "error" &&
          s.message.startsWith("The answer was sent back for a fix: ")
      )
    ).toBe(true)
    expect(claim.finishes[0]?.outcome).toBe("succeeded")
  })

  test("keeps its state in agent_state and resumes from it without routing or sweeping again", async () => {
    const first = investigation()
    await runLoop(
      first.claim,
      first.run,
      factory,
      new AbortController().signal,
      idle
    )
    const kept = first.claim.reports
      .map((r) => r.agent_state)
      .filter((s) => s !== undefined)
      .at(0)
    expect(kept).toBeDefined()
    expect((kept?.session as { task: string }).task).toBe("measure")

    const { claim, run } = investigation()
    claim.brief = () => ({
      brief: structured("investigate", investigatePrompt, true),
      agent_state: kept ?? null,
    })
    await runLoop(claim, run, factory, new AbortController().signal, idle)
    expect(claim.tools.calls.some((c) => c.hints?.sweep)).toBe(false)
    const steps = claim.reports.flatMap((r) => r.steps ?? [])
    expect(steps.some((s) => s.message.startsWith("Routed the question"))).toBe(
      false
    )
    expect(claim.reports.some((r) => r.task !== undefined)).toBe(false)
  })
})

describe("a harness create run", () => {
  test("refuses reads past its call limit without calling the server and stops after two stalled turns", async () => {
    const claim = new FakeClaim()
    claim.tools.specs = specs
    claim.brief = () => ({
      brief: structured("create", "harness keeps reading", false),
    })
    await runLoop(
      claim,
      claimed("harness keeps reading", { agent: { chat_calls: 1 } }),
      factory,
      new AbortController().signal,
      idle
    )
    expect(claim.tools.calls.filter((c) => c.name === "list_metrics")).toEqual(
      []
    )
    expect(claim.finishes).toHaveLength(1)
    expect(claim.finishes[0]).toMatchObject({
      outcome: "failed",
      failure_code: "no_progress",
    })
    expect(claim.finishes[0]?.usage.save_now_refusals).toBe(2)
    const steps = claim.reports.flatMap((r) => r.steps ?? [])
    expect(steps.map((s) => s.message)).toEqual([
      "Refused list_metrics: 1 model calls passed without a save",
      "Refused list_metrics: 1 model calls passed without a save",
      "Stopped: the model kept reading after 1 calls without a save",
    ])
    expect(steps.at(-1)).toMatchObject({ phase: "save", status: "error" })
  })
})

describe("a harness investigation in Code Mode", () => {
  test("reads through the program into the grounding record, and a computed figure stays unbacked", async () => {
    const { claim, run } = investigation({
      brief_sweep: false,
      code_mode: true,
    })
    claim.tools.specs = [
      ...specs,
      {
        name: "measure_window",
        description: "",
        inputSchema: {},
        readOnly: true,
      },
    ]
    claim.tools.handler = (call) =>
      Promise.resolve(
        call.name === "save_finding"
          ? reply({ meta: meta("finding") })
          : reply({
              content: JSON.stringify({
                values: [{ value: 0.5234, seconds_after_from: 60 }],
              }),
            })
      )
    const usage = {
      inputTokens: 0,
      outputTokens: 0,
      cacheReadTokens: 0,
      cacheWriteTokens: 0,
      calls: 1,
    }
    const program = `const r = await tools.measure_window({ query: "q" })
const v = r.values[0]
console.log(v.value, v.facts.value, (v.value * 3.7).toFixed(2))`
    const seen: { system: string; tools: string[][]; results: ToolResult[][] } =
      { system: "", tools: [], results: [] }
    let turn = 0
    const scripted: SessionFactory = (_settings, start) => {
      seen.system = start.system
      return Promise.resolve({
        next: (results, io) => {
          seen.tools.push(io.tools.map((t) => t.name))
          seen.results.push(results ?? [])
          turn++
          const calls =
            turn === 1
              ? [
                  {
                    id: "c1",
                    name: "run_code",
                    input: JSON.stringify({ code: program }),
                  },
                ]
              : [
                  {
                    id: `s${String(turn)}`,
                    name: "save_finding",
                    input: JSON.stringify({
                      title: "Checkout latency",
                      markdown:
                        "Checkout p95 latency is {{f1}}, and 1.94 s under load.",
                    }),
                  },
                ]
          return Promise.resolve({
            turn: { text: "", toolCalls: calls, stop: "tool_use", usage },
            attempts: 1,
          })
        },
        compact: async () => {},
      })
    }
    await runLoop(claim, run, scripted, new AbortController().signal, idle)

    expect(seen.system).toContain(
      "## Code\nrun_code runs a short TypeScript program"
    )
    expect(seen.tools[0]).toContain("run_code")
    const reads = claim.tools.calls.filter((c) => c.name === "measure_window")
    expect(reads).toHaveLength(1)
    expect(reads[0]?.turn?.calls).toBe(1)
    const content = seen.results[1]?.[0]?.content ?? ""
    const ran = JSON.parse(content.split("\n\n<note>")[0] ?? "") as {
      output: string
      calls: string[]
    }
    expect(ran.output).toBe("0.5234 f1 1.94\n")
    expect(ran.calls).toEqual(["measure_window ok"])
    const saves = claim.tools.calls.filter((c) => c.name === "save_finding")
    expect(saves.length).toBeGreaterThan(0)
    expect(saves.at(-1)?.args["unverified"]).toEqual([
      { kind: "figure", text: "1.94 s" },
    ])
    expect(claim.finishes[0]?.outcome).toBe("succeeded")
  })
})

describe("a swept investigation on the full route", () => {
  test("keeps its triage before the first model call", async () => {
    const { claim, run } = investigation()
    claim.brief = () => ({
      brief: structured("investigate", "look into checkout", true),
    })
    const crashed: SessionFactory = () =>
      Promise.reject(new Error("the process died here"))
    await runLoop(claim, run, crashed, new AbortController().signal, idle)
    expect(claim.tools.calls.some((c) => c.hints?.sweep)).toBe(true)
    expect(claim.reports.some((r) => r.task !== undefined)).toBe(false)
    const kept = claim.reports.find((r) => r.agent_state !== undefined)
    const carry = kept?.agent_state?.["carry"]
    expect(carry).toBeObject()
    expect(JSON.stringify(carry)).toContain('"leads":[')
  })
})
