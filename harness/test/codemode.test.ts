import { describe, expect, test } from "bun:test"
import {
  callableFromCode,
  codeModeIn,
  codeSpec,
  runCodeTool,
  withCodeTool,
} from "../src/code/mode"
import { Guard, toolPhase } from "../src/guard"
import { configureLog } from "../src/log"
import { agentSettings, type Usage } from "../src/protocol"
import { runLoop } from "../src/run"
import type { SessionFactory, ToolCall, ToolSpec } from "../src/session/types"
import { type Watch, executeTurn } from "../src/turn"
import { FakeClaim, FakeTools, claimed, meta, reply } from "./harness"

configureLog("error")

const signal = new AbortController().signal

const usage: Usage = {
  provider: "replay",
  model: "replay",
  input_tokens: 0,
  output_tokens: 0,
  cache_read_tokens: 0,
  cache_write_tokens: 0,
  model_calls: 1,
  failed_calls: 0,
  retries: 0,
  compactions: 0,
  renewals: 0,
  model_ms: 0,
  max_save_output_tokens: 0,
}

function spec(name: string, readOnly?: boolean): ToolSpec {
  return {
    name,
    description: "",
    inputSchema: {
      type: "object",
      properties: { query: { type: "string" } },
      required: ["query"],
    },
    ...(readOnly === undefined ? {} : { readOnly }),
  }
}

const offered: ToolSpec[] = [
  spec("query_range", true),
  spec("trace_stats", true),
  spec("call_mcp_tool", true),
  spec("list_metrics", true),
  spec("get_trace", true),
  spec("save_finding", true),
  spec("create_observation", false),
  spec("list_more_tools", true),
  spec("note_hypotheses", true),
  spec("lint_query", true),
  spec("get_dashboard", false),
]

function code(source: string, id = "c1"): ToolCall {
  return { id, name: runCodeTool, input: JSON.stringify({ code: source }) }
}

function parsed(content: string): Record<string, unknown> {
  return JSON.parse(content.split("\n\n<note>")[0] ?? "") as Record<
    string,
    unknown
  >
}

type Seen = Array<{ op: string; name: string }>

function guardWatch(guard: Guard, seen: Seen): Watch {
  const admissions = new Map<string, ReturnType<Guard["admit"]>>()
  const callOf = (call: ToolCall) => ({ name: call.name, input: call.input })
  return {
    beginTurn: (saves) => {
      guard.beginTurn({ saves })
    },
    admit: (call, args) => {
      seen.push({ op: "admit", name: call.name })
      const adm = guard.admit(callOf(call))
      admissions.set(call.id, adm)
      return adm.verdict === "refuse"
        ? { refused: true, content: adm.content ?? "" }
        : { refused: false, args }
    },
    settle: (call, _args, _admitted, r) => {
      seen.push({ op: "settle", name: call.name })
      const adm = admissions.get(call.id)
      if (adm !== undefined) {
        guard.settle(callOf(call), adm, {
          isError: r.isError,
          content: r.content,
          settled: r.meta.settled,
        })
      }
      return { content: r.content, notes: ["read note"] }
    },
    failed: (call) => {
      seen.push({ op: "failed", name: call.name })
      guard.endRead(callOf(call))
    },
    codeCall: () => {
      seen.push({ op: "count", name: "" })
      guard.countCodeCall()
    },
    endTurn: () => ({ notes: guard.endTurn().notes }),
  }
}

function investigation(calls: number): Guard {
  return Guard.create(
    {
      mode: "investigate",
      agent: agentSettings.parse({ investigation_calls: calls }),
      investigation: true,
      building: false,
    },
    (name) => toolPhase(name, name !== "create_observation")
  )
}

describe("callableFromCode", () => {
  test("takes the data reads and the list and get reads, never a save, a write, a widening or an outside tool", () => {
    expect(offered.filter(callableFromCode).map((s) => s.name)).toEqual([
      "query_range",
      "trace_stats",
      "list_metrics",
      "get_trace",
    ])
  })
})

describe("codeSpec", () => {
  test("declares only the callable tools and is read only", () => {
    const got = codeSpec(offered)
    expect(got?.name).toBe(runCodeTool)
    expect(got?.readOnly).toBe(true)
    expect(got?.inputSchema["required"]).toEqual(["code"])
    expect(got?.description).toContain(
      "  query_range(input: { query: string }): Promise<any>"
    )
    for (const left of [
      "save_finding(",
      "create_observation(",
      "list_more_tools(",
      "note_hypotheses(",
      "get_dashboard(",
    ]) {
      expect(got?.description).not.toContain(left)
    }
  })

  test("is absent when nothing is callable", () => {
    expect(codeSpec([spec("save_finding", true)])).toBeUndefined()
    expect(withCodeTool([spec("save_finding", true)])).toEqual([
      spec("save_finding", true),
    ])
  })

  test("is added once, after the server's tools", () => {
    const once = withCodeTool(offered)
    expect(once.at(-1)?.name).toBe(runCodeTool)
    expect(
      withCodeTool(once).filter((s) => s.name === runCodeTool)
    ).toHaveLength(1)
  })
})

describe("codeModeIn", () => {
  test("is on only for an investigation with the setting on", () => {
    const on = agentSettings.parse({ code_mode: true })
    const off = agentSettings.parse({})
    expect(codeModeIn("investigate", on)).toBe(true)
    expect(codeModeIn("investigate", off)).toBe(false)
    for (const mode of ["create", "revise", "suggest"]) {
      expect(codeModeIn(mode, on)).toBe(false)
    }
  })
})

describe("run_code in a turn", () => {
  const callable = new Set(["query_range", "list_metrics"])

  test("every call goes through the watch and reaches the server with the turn", async () => {
    const tools = new FakeTools()
    tools.handler = (call) =>
      Promise.resolve(
        reply({ content: JSON.stringify({ value: call.args["query"] }) })
      )
    const seen: Seen = []
    const out = await executeTurn(
      tools,
      [
        code(
          `const [a, b] = await Promise.all([tools.query_range({ query: "a" }), tools.query_range({ query: "b" })])
console.log(a.value, b.value)`
        ),
      ],
      "turn-1",
      usage,
      signal,
      guardWatch(investigation(30), seen),
      callable
    )
    expect(tools.calls.map((c) => c.args)).toEqual([
      { query: "a" },
      { query: "b" },
    ])
    for (const call of tools.calls) {
      expect(call.turn).toEqual({ id: "turn-1", calls: 1, saves: 0, usage })
    }
    expect(seen.filter((s) => s.op === "count")).toHaveLength(2)
    expect(seen.filter((s) => s.op === "admit")).toHaveLength(2)
    expect(seen.filter((s) => s.op === "settle")).toHaveLength(2)
    const result = out.results[0]
    expect(result?.isError).toBe(false)
    expect(result?.prunable).toBe(true)
    expect(parsed(result?.content ?? "")).toEqual({
      output: "a b\n",
      calls: ["query_range ok", "query_range ok"],
      notes: ["read note"],
    })
  })

  test("a refused call never reaches the server and the program reads the refusal", async () => {
    const tools = new FakeTools()
    const seen: Seen = []
    const guard = investigation(6)
    guard.state.window.calls = 3
    const out = await executeTurn(
      tools,
      [
        code(
          `for (let i = 0; i < 4; i++) {
  const r = await tools.list_metrics({ query: String(i) })
  console.log(r.code ?? "ok")
}`
        ),
      ],
      "turn-2",
      usage,
      signal,
      guardWatch(guard, seen),
      callable
    )
    expect(tools.calls).toHaveLength(2)
    expect(parsed(out.results[0]?.content ?? "")).toMatchObject({
      output: "ok\nok\ninvalid_request\ninvalid_request\n",
      calls: [
        "list_metrics ok",
        "list_metrics ok",
        "list_metrics refused",
        "list_metrics refused",
      ],
    })
    expect(guard.state.window.calls).toBe(7)
  })

  test("a failed call tells the watch and the program gets tool_unavailable", async () => {
    const tools = new FakeTools()
    tools.handler = () => Promise.reject(new Error("transport"))
    const seen: Seen = []
    const out = await executeTurn(
      tools,
      [code(`console.log((await tools.list_metrics({ query: "x" })).code)`)],
      "turn-3",
      usage,
      signal,
      guardWatch(investigation(30), seen),
      callable
    )
    expect(seen.map((s) => s.op)).toEqual(["count", "admit", "failed"])
    expect(parsed(out.results[0]?.content ?? "")).toMatchObject({
      output: "tool_unavailable\n",
      calls: ["list_metrics error"],
    })
  })

  test("a program error is an error result with what was printed before it", async () => {
    const tools = new FakeTools()
    const out = await executeTurn(
      tools,
      [code(`console.log("before")\nthrow new Error("broke")`)],
      "turn-4",
      usage,
      signal,
      guardWatch(investigation(30), []),
      callable
    )
    expect(out.results[0]?.isError).toBe(true)
    expect(out.results[0]?.prunable).toBe(false)
    expect(parsed(out.results[0]?.content ?? "")).toEqual({
      output: "before\n",
      calls: [],
      error: "Error: broke",
    })
  })

  test("saves cannot be called from code and run after it as direct calls", async () => {
    const tools = new FakeTools()
    tools.handler = (call) =>
      Promise.resolve(
        call.name === "save_finding"
          ? reply({ meta: meta("finding") })
          : reply()
      )
    const out = await executeTurn(
      tools,
      [
        { id: "s", name: "save_finding", input: "{}" },
        code("console.log(typeof (tools as any).save_finding)"),
        { id: "r", name: "list_metrics", input: "{}" },
      ],
      "turn-5",
      usage,
      signal,
      guardWatch(investigation(30), []),
      callable
    )
    expect(tools.calls.map((c) => c.name)).toEqual([
      "list_metrics",
      "save_finding",
    ])
    expect(parsed(out.results[1]?.content ?? "")).toMatchObject({
      output: "undefined\n",
    })
  })

  test("an empty program is refused before it runs", async () => {
    const out = await executeTurn(
      new FakeTools(),
      [code("  ")],
      "turn-6",
      usage,
      signal,
      guardWatch(investigation(30), []),
      callable
    )
    expect(parsed(out.results[0]?.content ?? "")).toMatchObject({
      code: "invalid_arguments",
    })
  })

  test("without code mode run_code goes to the server like any other name", async () => {
    const tools = new FakeTools()
    await executeTurn(tools, [code("console.log(1)")], "turn-7", usage, signal)
    expect(tools.calls.map((c) => c.name)).toEqual([runCodeTool])
  })
})

describe("run_code in a run", () => {
  async function offeredTo(
    kind: string,
    agent: { code_mode?: boolean },
    extra: { intent?: string; dashboard_id?: string } = {}
  ): Promise<string[]> {
    const claim = new FakeClaim()
    claim.tools.specs = offered
    let seen: readonly ToolSpec[] = []
    const factory: SessionFactory = () =>
      Promise.resolve({
        next: (_results, io) => {
          seen = io.tools
          return Promise.reject(new Error("stop here"))
        },
        compact: async () => {},
      })
    await runLoop(
      claim,
      claimed("why", { kind, agent, ...extra }),
      factory,
      signal,
      { heartbeatMs: 60_000, textFlushMs: 60_000 }
    )
    return seen.map((s) => s.name)
  }

  test("is offered in an investigation with the setting on", async () => {
    expect(await offeredTo("investigate", { code_mode: true })).toContain(
      runCodeTool
    )
  })

  test("is off by default", async () => {
    expect(await offeredTo("investigate", {})).not.toContain(runCodeTool)
  })

  test("is never offered in a build, a revision or a suggestion", async () => {
    expect(await offeredTo("build", { code_mode: true })).not.toContain(
      runCodeTool
    )
    expect(
      await offeredTo("build", { code_mode: true }, { dashboard_id: "d" })
    ).not.toContain(runCodeTool)
    expect(
      await offeredTo("build", { code_mode: true }, { intent: "suggest" })
    ).not.toContain(runCodeTool)
  })

  test("a server tool named run_code is never offered in its place", async () => {
    const claim = new FakeClaim()
    claim.tools.specs = [...offered, spec(runCodeTool, false)]
    let seen: readonly ToolSpec[] = []
    await runLoop(
      claim,
      claimed("why", { kind: "investigate", agent: {} }),
      () =>
        Promise.resolve({
          next: (_results, io) => {
            seen = io.tools
            return Promise.reject(new Error("stop here"))
          },
          compact: async () => {},
        }),
      signal,
      { heartbeatMs: 60_000, textFlushMs: 60_000 }
    )
    expect(seen.map((s) => s.name)).not.toContain(runCodeTool)
  })
})
