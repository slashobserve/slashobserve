import { describe, expect, test } from "bun:test"
import { readdirSync } from "node:fs"
import { join } from "node:path"
import {
  causeText,
  changesText,
  chatText,
  definitionText,
  referencesText,
  runInputContext,
  siblingsText,
  subjectText,
  threadText,
} from "../../src/brief/runinput"
import { render } from "../../src/brief/render"
import { type RunInput, runBrief, runInput } from "../../src/protocol"
import { fixtureDir } from "../harness"

const goldenDir = join(
  import.meta.dir,
  "..",
  "..",
  "..",
  "spec",
  "examples",
  "run_input"
)
const wantDir = join(fixtureDir, "run_input")
const update = process.env["UPDATE_GOLDENS"] === "1"
const now = new Date("2026-12-01T12:00:00Z")

type Want = { definition: string; context: string }

async function load(name: string): Promise<RunInput> {
  return runInput.parse(await Bun.file(join(goldenDir, name)).json())
}

async function briefWith(input: RunInput | null, fixture = "ask-with-context") {
  const base = (await Bun.file(
    join(fixtureDir, "brief", fixture + ".json")
  ).json()) as { brief: Record<string, unknown> }
  const request = base.brief["request"] as Record<string, unknown>
  return runBrief.parse({
    ...base.brief,
    request: {
      ...request,
      prompt: "OLD PROMPT",
      thread_context: "OLD THREAD",
      continue_note: "OLD NOTE",
    },
    run_input: input,
  })
}

const state = {
  task: "" as const,
  loop: false,
  facts: false,
  code: false,
  ledger: [],
  triage: "",
  digest: [],
}

function rendered(brief: ReturnType<typeof runBrief.parse>) {
  return render(brief, "", state, now)
}

const files = readdirSync(goldenDir).filter((f) => f.endsWith(".json"))

describe("a brief with a run input", () => {
  test.each(files)("renders %s as its golden", async (file) => {
    const input = await load(file)
    const plain = rendered(await briefWith(null))
    const got = rendered(await briefWith(input))
    expect(got.system.startsWith(plain.system + "\n\n")).toBe(true)
    const have: Want = {
      definition: got.system.slice(plain.system.length + 2),
      context: got.context,
    }
    const path = join(wantDir, file)
    if (update) {
      await Bun.write(path, JSON.stringify(have, null, 2) + "\n")
    }
    expect(have).toEqual((await Bun.file(path).json()) as Want)
  })

  test.each(files)("takes nothing of the old fields in %s", async (file) => {
    const got = rendered(await briefWith(await load(file)))
    for (const old of ["OLD PROMPT", "OLD THREAD", "OLD NOTE"]) {
      expect(got.user).not.toContain(old)
    }
    expect(got.user).not.toContain("blk9")
  })

  test("asks the cause message and no other", async () => {
    const got = rendered(await briefWith(await load("home-inline-ask.json")))
    expect(
      got.user.endsWith("<request>\nand the day before?\n</request>")
    ).toBe(true)
  })

  test("reads the anchor from the cause layer", async () => {
    const got = rendered(
      await briefWith(await load("observer-thread-investigate.json"))
    )
    expect(got.context).toContain("2026-12-01 10:05 UTC")
  })

  test("sends the cause's continue note as the person's note", async () => {
    const input = await load("home-inline-ask.json")
    input.layers.cause.continue_note = "carry on"
    const got = rendered(await briefWith(input))
    expect(got.context).toContain("The person's note for this run: carry on")
  })

  test("builds a dashboard from the cause message", async () => {
    const input = await load("home-inline-ask.json")
    const got = rendered(await briefWith(input, "create-fresh"))
    expect(
      got.user.endsWith("<request>\nand the day before?\n</request>")
    ).toBe(true)
    expect(
      got.system.endsWith(
        "Dana Rao can read the folders Payments and Platform."
      )
    ).toBe(true)
    expect(got.user).toContain("Earlier in this chat (oldest first):")
  })

  test("is the old path when there is no run input", async () => {
    const got = rendered(await briefWith(null))
    expect(got.user).toContain("OLD THREAD")
    expect(got.user).toContain("OLD PROMPT")
    expect(got.user).toContain("OLD NOTE")
  })
})

describe("the layer renderers", () => {
  test.each([
    [
      "an Observer",
      {
        kind: "observer" as const,
        name: "Observer",
        instructions: "",
        scope: "Dana may read Payments.",
      },
      "You are Observer.\n\nDana may read Payments.",
    ],
    [
      "a saved agent",
      {
        kind: "saved_agent" as const,
        name: "Watcher",
        instructions: "Watch p99.",
        scope: "",
      },
      "You are Watcher.\n\nYour instructions:\nWatch p99.",
    ],
    [
      "a connected agent",
      {
        kind: "connected_agent" as const,
        name: "Claude",
        instructions: "",
        scope: "",
      },
      "You are Claude.",
    ],
  ])("the definition of %s", (_, d, want) => {
    expect(definitionText(d, 0)).toBe(want)
  })

  test("a trimmed definition says so", () => {
    const d = {
      kind: "saved_agent" as const,
      name: "W",
      instructions: "Watch…",
      scope: "",
    }
    expect(definitionText(d, 1)).toContain("Watch… (shortened to fit)")
  })

  test("Home has no subject, a card has its text and links", () => {
    expect(subjectText(null, 0)).toBe("")
    expect(
      subjectText(
        {
          kind: "dashboard",
          id: "d1",
          title: "Checkout",
          text: "6 panels.",
          links: [{ kind: "observation", id: "o1", name: "Failover" }],
        },
        0
      )
    ).toBe(
      'Subject: dashboard "Checkout" (id d1)\n6 panels.\nLinked:\n- observation "Failover" (id o1)'
    )
  })

  const cause = {
    kind: "message" as const,
    message: {
      id: "m1",
      author: "Dana",
      kind: "message" as const,
      created_at: "2026-12-01T10:00:00Z",
      body: "why",
      reactions: "",
      digested: false,
    },
    refs: [],
    pointer: {
      anchor: null,
      block_id: null,
      observation_id: null,
      thread_ask: false,
    },
    wake: null,
    continue_note: "",
  }

  test("a person's message adds nothing to the cause text", () => {
    expect(causeText(cause, 0)).toBe("")
  })

  test("a wake gives its trigger, rule, value, time and hop", () => {
    expect(
      causeText(
        {
          ...cause,
          kind: "wake",
          wake: {
            trigger: "p99 high",
            rule: "metric_threshold",
            value: "1.2s",
            at: "2026-12-01T10:05:00Z",
            hop: 2,
          },
        },
        0
      )
    ).toBe(
      'Why you woke: the trigger "p99 high" (rule metric_threshold) fired at 2026-12-01 10:05 UTC with the value 1.2s, hop 2.'
    )
  })

  test("a system root says no person asked", () => {
    expect(causeText({ ...cause, kind: "system" }, 0)).toContain(
      "started by the system"
    )
  })

  const reply = {
    id: "m2",
    author: "Lee",
    kind: "message" as const,
    created_at: "2026-12-01T10:01:00Z",
    body: "the deploy",
    reactions: "👍 2",
    digested: false,
  }

  test("the thread leaves out the request itself and names ids and reactions", () => {
    expect(threadText([cause.message, reply], "m1", 0)).toBe(
      "The request was asked in this thread (earlier messages, oldest first):\n\n[m2] Lee: the deploy\n(reactions: 👍 2)"
    )
  })

  test("a thread of only the request is empty, unless messages were left out", () => {
    expect(threadText([cause.message], "m1", 0)).toBe("")
    expect(threadText([cause.message], "m1", 3)).toContain(
      "3 earlier messages left out"
    )
  })

  test("a shortened message says so", () => {
    expect(threadText([{ ...reply, digested: true }], "m1", 0)).toContain(
      "[m2] Lee (shortened): the deploy"
    )
  })

  test("the chat shows its root, other threads and earlier messages", () => {
    const text = chatText(
      {
        root: reply,
        digests: [
          {
            thread_id: "t1",
            text: "is cart healthy",
            state: "resolved",
            result_kind: "answer",
            title: "yes",
          },
        ],
        messages: [{ ...reply, id: "m3", author: "Observer" }],
      },
      2
    )
    expect(text).toBe(
      [
        "The thread is on this message in the chat:\n[m2] Lee: the deploy\n(reactions: 👍 2)",
        "Other threads in this chat:\n- is cart healthy [resolved, answer] - yes (thread t1)",
        "Earlier in this chat (oldest first):\n[m3] Observer: the deploy\n(reactions: 👍 2)\n- ... and 2 more entries left out",
      ].join("\n\n")
    )
    expect(chatText({ root: null, digests: [], messages: [] }, 0)).toBe("")
  })

  test("siblings, references and changes are empty when there are none", () => {
    expect(siblingsText([], 0)).toBe("")
    expect(referencesText([], 0)).toBe("")
    expect(changesText([], 0)).toBe("")
  })

  test("siblings with no state or title are plain", () => {
    expect(
      siblingsText(
        [{ thread_id: "t", text: "hi", state: "", result_kind: "", title: "" }],
        1
      )
    ).toBe(
      "Related threads:\n- hi (thread t)\n- ... and 1 more threads left out"
    )
  })

  test("references indent their text under the card", () => {
    expect(
      referencesText(
        [
          {
            kind: "observation",
            id: "o1",
            title: "Failover",
            text: "4s lag",
            links: [],
          },
        ],
        0
      )
    ).toBe(
      'Objects the request names:\n- observation "Failover" (id o1)\n  4s lag'
    )
  })

  test("changes list one line each", () => {
    expect(changesText(["a", "b"], 4)).toBe(
      "What changed since you last looked:\n- a\n- b\n- ... and 4 more changes left out"
    )
  })

  test("layers come out in a fixed order and empty ones leave no gap", async () => {
    const text = runInputContext(await load("observer-thread-investigate.json"))
    const at = [
      "Subject:",
      "Objects the request",
      "What changed",
      "Related threads",
      "The thread is on",
      "The request was asked",
    ].map((needle) => text.indexOf(needle))
    expect(at.every((n) => n >= 0)).toBe(true)
    expect(at).toEqual([...at].sort((a, b) => a - b))
    expect(text).not.toContain("\n\n\n")
  })
})
