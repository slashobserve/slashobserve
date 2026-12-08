import { render, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { TimeRangeControl } from "./time-range-picker"

function open(value = { from: "now-1h", to: "now" }) {
  const onChange = vi.fn()
  render(
    <TimeRangeControl
      value={value}
      onChange={onChange}
      zone="Asia/Kolkata"
      defaultOpen
    />
  )
}

describe("the time range picker", () => {
  it("shows an absolute range on the clock of its zone, not as ISO", () => {
    open({
      from: "2026-12-08T14:00:29.000Z",
      to: "2026-12-08T16:00:29.000Z",
    })
    expect(screen.getByLabelText("From")).toHaveValue("2026-12-08 19:30:29")
    expect(screen.getByLabelText("To")).toHaveValue("2026-12-08 21:30:29")
  })
})
