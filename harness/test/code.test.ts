import { describe, expect, test } from "bun:test"
import { declarations, typeOf } from "../src/code/declare"
import {
  type Bridge,
  type CodeLimits,
  codeLimits,
  loadQuickJS,
  runCode,
} from "../src/code/sandbox"

const signal = new AbortController().signal

const echo: Bridge = async (tool, input) => {
  await new Promise((resolve) => setTimeout(resolve, 1))
  return { text: JSON.stringify({ tool, input }), status: "ok" }
}

function limits(over: Partial<CodeLimits>): CodeLimits {
  return { ...codeLimits, ...over }
}

describe("typeOf", () => {
  test("turns a JSON schema into a TypeScript type", () => {
    expect(
      typeOf({
        type: "object",
        properties: {
          datasource: { type: "string" },
          limit: { type: "integer" },
          step: { type: ["string", "null"] },
          kind: { type: "string", enum: ["range", "instant"] },
          labels: { type: "object", additionalProperties: { type: "string" } },
          series: {
            type: "array",
            items: {
              type: "object",
              properties: {
                name: { type: "string" },
                last: { type: "number" },
              },
              required: ["name"],
            },
          },
          "two words": { const: 1 },
          either: { anyOf: [{ type: "string" }, { type: "boolean" }] },
          open: {},
        },
        required: ["datasource"],
      })
    ).toBe(
      '{ datasource: string; limit?: number; step?: string | null; kind?: "range" | "instant"; labels?: Record<string, string>; series?: { name: string; last?: number }[]; "two words"?: 1; either?: string | boolean; open?: unknown }'
    )
  })

  test("groups a union inside an array and stops at the depth cap", () => {
    expect(
      typeOf({ type: "array", items: { type: ["string", "number"] } })
    ).toBe("(string | number)[]")
    let deep: Record<string, unknown> = { type: "string" }
    for (let i = 0; i < 8; i++) {
      deep = { type: "object", properties: { a: deep }, required: ["a"] }
    }
    expect(typeOf(deep)).toBe("{ a: { a: { a: { a: { a: unknown } } } } }")
  })

  test("writes a long enum as its base type", () => {
    const many = Array.from({ length: 13 }, (_, i) => `v${String(i)}`)
    expect(typeOf({ enum: many })).toBe("string")
    expect(typeOf({ enum: many.slice(0, 2) })).toBe('"v0" | "v1"')
  })

  test("reads an object whose anyOf only names required fields", () => {
    expect(
      typeOf({
        type: "object",
        properties: { kind: { type: "string" }, code: { type: "string" } },
        anyOf: [{ required: ["kind"] }, { required: ["code"] }],
      })
    ).toBe("{ kind?: string; code?: string }")
  })
})

describe("declarations", () => {
  test("declare every tool with its input and output", () => {
    expect(
      declarations([
        {
          name: "query_instant",
          inputSchema: {
            type: "object",
            properties: { query: { type: "string" } },
            required: ["query"],
          },
          outputSchema: {
            type: "object",
            properties: { kind: { type: "string" } },
          },
        },
        { name: "get_trace", inputSchema: { type: "object" } },
      ])
    ).toBe(
      [
        "declare const tools: {",
        "  query_instant(input: { query: string }): Promise<{ kind?: string }>",
        "  get_trace(input: Record<string, unknown>): Promise<any>",
        "}",
        "declare const console: { log(...values: unknown[]): void }",
      ].join("\n")
    )
  })
})

describe("runCode", () => {
  test("loads the QuickJS module once", async () => {
    expect(await loadQuickJS()).toBe(await loadQuickJS())
  })

  test("strips types, awaits tools and returns only what was printed", async () => {
    const run = await runCode(
      `type Row = { tool: string; input: { n: number } }
const rows: Row[] = await Promise.all([1, 2].map((n) => tools.read_one({ n })))
console.log(rows.map((r) => r.input.n), "done")`,
      ["read_one"],
      echo,
      signal
    )
    expect(run).toEqual({
      output: "[1,2] done\n",
      printedBytes: 11,
      calls: [
        { tool: "read_one", status: "ok" },
        { tool: "read_one", status: "ok" },
      ],
    })
  })

  test("has no network, files, timers or host globals", async () => {
    const run = await runCode(
      `const g = globalThis as Record<string, unknown>
console.log(["fetch", "XMLHttpRequest", "WebSocket", "setTimeout", "setInterval", "require", "process", "Bun", "std", "os", "__call", "__print"].map((k) => typeof g[k]).join(","))`,
      [],
      echo,
      signal
    )
    expect(run.output).toBe(
      Array.from({ length: 12 }, () => "undefined").join(",") + "\n"
    )
    expect(run.error).toBeUndefined()
  })

  test("offers only the tools it was given", async () => {
    let called = 0
    const run = await runCode(
      "console.log(typeof (tools as any).save_finding, Object.keys(tools).join())",
      ["read_one"],
      () => {
        called++
        return Promise.resolve({ text: "{}", status: "ok" })
      },
      signal
    )
    expect(run.output).toBe("undefined read_one\n")
    expect(called).toBe(0)
  })

  test("interrupts a CPU loop at the time limit", async () => {
    const started = Date.now()
    const run = await runCode(
      "while (true) {}",
      [],
      echo,
      signal,
      limits({ timeMs: 200 })
    )
    expect(run.error).toBe("the code ran past its 0.2 s limit")
    expect(Date.now() - started).toBeLessThan(5_000)
  })

  test("stops waiting on slow calls at the time limit and cancels them", async () => {
    let cancelled = false
    const run = await runCode(
      "await tools.slow({})\nconsole.log('never')",
      ["slow"],
      (_tool, _input, abort) =>
        new Promise((_resolve, reject) => {
          abort.addEventListener("abort", () => {
            cancelled = true
            reject(new Error("aborted"))
          })
        }),
      signal,
      limits({ timeMs: 100 })
    )
    expect(run.error).toBe("the code ran past its 0.1 s limit")
    expect(run.output).toBe("")
    expect(cancelled).toBe(true)
  })

  test("caps memory", async () => {
    const run = await runCode(
      "const a: ArrayBuffer[] = []\nwhile (true) a.push(new ArrayBuffer(1 << 20))",
      [],
      echo,
      signal,
      limits({ memoryBytes: 8 << 20 })
    )
    expect(run.error).toBe("InternalError: out of memory")
  })

  test("caps the stack", async () => {
    const run = await runCode(
      "const f = (n: number): number => f(n + 1) + 1\nf(0)",
      [],
      echo,
      signal
    )
    expect(run.error).toBe("InternalError: stack overflow")
  })

  test("answers calls past the call cap without making them", async () => {
    let made = 0
    const run = await runCode(
      `const out = []
for (let i = 0; i < 5; i++) out.push(await tools.read_one({ i }))
console.log(out.map((o) => o.code ?? "ok").join(","))`,
      ["read_one"],
      () => {
        made++
        return Promise.resolve({ text: "{}", status: "ok" })
      },
      signal,
      limits({ calls: 3 })
    )
    expect(made).toBe(3)
    expect(run.output).toBe("ok,ok,ok,code_call_limit,code_call_limit\n")
    expect(run.calls.map((c) => c.status)).toEqual([
      "ok",
      "ok",
      "ok",
      "over_limit",
    ])
  })

  test("runs at most the in-flight cap of calls at once", async () => {
    let inFlight = 0
    let peak = 0
    const run = await runCode(
      "await Promise.all(Array.from({ length: 10 }, (_, i) => tools.read_one({ i })))",
      ["read_one"],
      async () => {
        inFlight++
        peak = Math.max(peak, inFlight)
        await new Promise((resolve) => setTimeout(resolve, 10))
        inFlight--
        return { text: "{}", status: "ok" }
      },
      signal
    )
    expect(run.error).toBeUndefined()
    expect(run.calls).toHaveLength(10)
    expect(peak).toBe(codeLimits.inFlight)
  })

  test("caps the output and counts what was printed", async () => {
    const run = await runCode(
      "for (let i = 0; i < 100; i++) console.log('y'.repeat(99))",
      [],
      echo,
      signal,
      limits({ outputBytes: 1000 })
    )
    expect(Buffer.byteLength(run.output)).toBe(1000)
    expect(run.printedBytes).toBe(10_000)
  })

  test("reports a thrown error, a parse error and a promise that never settles", async () => {
    expect(
      (await runCode("throw new Error('boom')", [], echo, signal)).error
    ).toBe("Error: boom")
    expect((await runCode("const x = ;", [], echo, signal)).error).toStartWith(
      "the code did not parse: "
    )
    expect(
      (await runCode("await new Promise(() => {})", [], echo, signal)).error
    ).toBe("the code waited on a promise that never settles")
  })

  test("gives a failed or refused call its result and records its status", async () => {
    const run = await runCode(
      "const r = await tools.read_one({})\nconsole.log(r.code)",
      ["read_one"],
      () =>
        Promise.resolve({
          text: JSON.stringify({ code: "repeated_read", message: "no" }),
          status: "refused",
        }),
      signal
    )
    expect(run.output).toBe("repeated_read\n")
    expect(run.calls).toEqual([{ tool: "read_one", status: "refused" }])
  })

  test("refuses an input that is not an object", async () => {
    const run = await runCode(
      "console.log((await tools.read_one(3 as any)).code)",
      ["read_one"],
      echo,
      signal
    )
    expect(run.output).toBe("invalid_arguments\n")
    expect(run.calls).toEqual([])
  })
})
