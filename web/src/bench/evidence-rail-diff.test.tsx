import { render, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { RailSlotContext, type RailSlot } from "./evidence-context"
import { RailSpecDiff } from "./evidence-rail-diff"

function slot(overrides: Partial<RailSlot>): RailSlot {
  return { target: null, shown: null, register: () => () => {}, ...overrides }
}

describe("RailSpecDiff", () => {
  it("shows the fallback where no rail hosts it", () => {
    render(
      <RailSpecDiff requestId="r1" header="v7 → v8" fallback={<p>inline</p>}>
        <p>in the rail</p>
      </RailSpecDiff>
    )
    expect(screen.getByText("inline")).toBeInTheDocument()
    expect(screen.queryByText("in the rail")).toBeNull()
  })

  it("registers with the rail and moves into its tab once the rail shows it", () => {
    const target = document.createElement("div")
    document.body.append(target)
    const unregister = vi.fn()
    const register = vi.fn(() => unregister)
    const { rerender, unmount } = render(
      <RailSlotContext value={slot({ register })}>
        <RailSpecDiff requestId="r1" header="v7 → v8" fallback={<p>inline</p>}>
          <p>in the rail</p>
        </RailSpecDiff>
      </RailSlotContext>
    )
    expect(register).toHaveBeenCalledWith({
      requestId: "r1",
      header: "v7 → v8",
    })
    expect(screen.getByText("inline")).toBeInTheDocument()

    rerender(
      <RailSlotContext value={slot({ register, target, shown: "r1" })}>
        <RailSpecDiff requestId="r1" header="v7 → v8" fallback={<p>inline</p>}>
          <p>in the rail</p>
        </RailSpecDiff>
      </RailSlotContext>
    )
    expect(screen.queryByText("inline")).toBeNull()
    expect(target).toHaveTextContent("in the rail")

    unmount()
    expect(unregister).toHaveBeenCalled()
    target.remove()
  })

  it("stays inline while the rail shows another run's diff", () => {
    const target = document.createElement("div")
    render(
      <RailSlotContext value={slot({ target, shown: "r2" })}>
        <RailSpecDiff requestId="r1" header="v7 → v8" fallback={<p>inline</p>}>
          <p>in the rail</p>
        </RailSpecDiff>
      </RailSlotContext>
    )
    expect(screen.getByText("inline")).toBeInTheDocument()
    expect(target).toBeEmptyDOMElement()
  })
})
