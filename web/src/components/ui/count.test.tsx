import { render, screen } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { Count } from "./count"

function counted() {
  return screen.getByText(/\d/)
}

describe("Count", () => {
  it("is a round 18px chip with 11px semibold tabular figures", () => {
    render(<Count value={5} />)
    const chip = counted()
    expect(chip.className).toContain("h-[18px]")
    expect(chip.className).toContain("min-w-[18px]")
    expect(chip.className).toContain("px-[5px]")
    expect(chip.className).toContain("rounded-full")
    expect(chip.className).toContain("text-[11px]")
    expect(chip.className).toContain("leading-4")
    expect(chip.className).toContain("items-center")
    expect(chip.className).toContain("font-semibold")
    expect(chip.className).toContain("tabular-nums")
    expect(chip.className).toContain("whitespace-nowrap")
  })

  it("fills neutral with the muted surface and unread with primary", () => {
    const { rerender } = render(<Count value={5} />)
    expect(counted().className).toContain("bg-muted")
    expect(counted().className).toContain("text-muted-foreground")
    rerender(<Count value={5} tone="unread" />)
    expect(counted().className).toContain("bg-primary")
    expect(counted().className).toContain("text-primary-foreground")
  })

  it("switches a neutral count on a selected tab to the surface fill and an edge", () => {
    const { rerender } = render(<Count value={5} selected />)
    expect(counted().className).toContain("bg-background")
    expect(counted().className).toContain("border-border")
    rerender(<Count value={5} tone="unread" selected />)
    expect(counted().className).toContain("bg-primary")
    expect(counted().className).not.toContain("bg-background")
  })

  it("sits after its label inline and above the icon corner as an overlay", () => {
    const { rerender } = render(<Count value={5} />)
    expect(counted().className).toContain("ml-1.5")
    expect(counted().className).not.toContain("absolute")
    expect(counted()).not.toHaveAttribute("aria-hidden")
    rerender(<Count value={5} placement="overlay" />)
    expect(counted().className).toContain("absolute")
    expect(counted().className).toContain("bottom-full")
    expect(counted().className).toContain("left-full")
    expect(counted().className).toContain("-translate-x-1")
    expect(counted().className).toContain("translate-y-1")
    expect(counted().className).toContain("ring-2")
    expect(counted().className).toContain("ring-background")
    expect(counted()).toHaveAttribute("aria-hidden", "true")
  })

  it("caps an overlay at 99+ and groups thousands inline", () => {
    const { rerender } = render(<Count value={99} placement="overlay" />)
    expect(counted()).toHaveTextContent("99")
    rerender(<Count value={100} placement="overlay" />)
    expect(counted()).toHaveTextContent("99+")
    rerender(<Count value={71996} />)
    expect(counted()).toHaveTextContent("71,996")
    rerender(<Count value={500} more />)
    expect(counted()).toHaveTextContent("500+")
  })

  it("shows zero for a neutral inline count and hides it for unread and overlay", () => {
    const { container, rerender } = render(<Count value={0} />)
    expect(container).toHaveTextContent("0")
    rerender(<Count value={0} tone="unread" />)
    expect(container).toBeEmptyDOMElement()
    rerender(<Count value={0} placement="overlay" />)
    expect(container).toBeEmptyDOMElement()
    rerender(<Count value={0} tone="unread" placement="overlay" />)
    expect(container).toBeEmptyDOMElement()
  })
})
