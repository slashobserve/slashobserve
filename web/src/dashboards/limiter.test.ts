import { describe, expect, it } from "vitest"

import { createLimiter, panelRequestLimiter } from "./limiter"

function deferred<T = void>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

describe("createLimiter", () => {
  it("runs at most max tasks at once, in FIFO order", async () => {
    const limiter = createLimiter(2)
    const gates = [deferred(), deferred(), deferred()]
    const started: number[] = []
    const results = gates.map((gate, index) =>
      limiter.run(async () => {
        started.push(index)
        await gate.promise
        return index
      })
    )
    await Promise.resolve()
    expect(started).toEqual([0, 1])
    gates[0]!.resolve()
    await expect(results[0]).resolves.toBe(0)
    await Promise.resolve()
    expect(started).toEqual([0, 1, 2])
    gates[1]!.resolve()
    gates[2]!.resolve()
    await expect(Promise.all(results)).resolves.toEqual([0, 1, 2])
  })

  it("removes a task aborted while queued and rejects with the reason", async () => {
    const limiter = createLimiter(1)
    const gate = deferred()
    const first = limiter.run(() => gate.promise)
    const controller = new AbortController()
    let ran = false
    const queued = limiter.run(() => {
      ran = true
      return Promise.resolve()
    }, controller.signal)
    controller.abort(new Error("gone"))
    await expect(queued).rejects.toThrow("gone")
    gate.resolve()
    await first
    await Promise.resolve()
    expect(ran).toBe(false)
  })

  it("rejects immediately for an already aborted signal", async () => {
    const limiter = createLimiter(1)
    const controller = new AbortController()
    controller.abort(new Error("early"))
    await expect(
      limiter.run(() => Promise.resolve(1), controller.signal)
    ).rejects.toThrow("early")
  })

  it("frees the slot when a task fails", async () => {
    const limiter = createLimiter(1)
    await expect(
      limiter.run(() => Promise.reject(new Error("boom")))
    ).rejects.toThrow("boom")
    await expect(limiter.run(() => Promise.resolve("ok"))).resolves.toBe("ok")
  })

  it("turns a synchronous throw into a rejection", async () => {
    const limiter = createLimiter(1)
    await expect(
      limiter.run(() => {
        throw new Error("sync")
      })
    ).rejects.toThrow("sync")
    await expect(limiter.run(() => Promise.resolve("ok"))).resolves.toBe("ok")
  })
})

describe("reserve", () => {
  function counting(limiter: ReturnType<typeof createLimiter>) {
    const gate = deferred()
    let started = 0
    const run = () =>
      limiter.run(() => {
        started++
        return gate.promise
      })
    return { run, started: () => started, open: gate.resolve }
  }

  it("lowers the tasks run at once while held and drains when released", async () => {
    const limiter = createLimiter(4)
    const release = limiter.reserve()
    const tasks = counting(limiter)
    const runs = Array.from({ length: 4 }, tasks.run)
    expect(tasks.started()).toBe(3)
    release()
    expect(tasks.started()).toBe(4)
    tasks.open()
    await Promise.all(runs)
  })

  it("counts a release once and never stops every task", async () => {
    const limiter = createLimiter(2)
    const first = limiter.reserve()
    const second = limiter.reserve()
    const tasks = counting(limiter)
    const runs = Array.from({ length: 3 }, tasks.run)
    expect(tasks.started()).toBe(1)
    first()
    first()
    expect(tasks.started()).toBe(1)
    second()
    expect(tasks.started()).toBe(2)
    tasks.open()
    await Promise.all(runs)
  })
})

describe("panelRequestLimiter", () => {
  it("runs four panel requests at once, leaving the sixth HTTP/1.1 connection for saves beside one dashboard stream", async () => {
    const gate = deferred()
    let started = 0
    const runs = Array.from({ length: 6 }, () =>
      panelRequestLimiter.run(() => {
        started++
        return gate.promise
      })
    )
    expect(started).toBe(4)
    gate.resolve()
    await Promise.all(runs)
    expect(started).toBe(6)
  })
})
