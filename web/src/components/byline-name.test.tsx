import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { describe, expect, it } from "vitest"

import { BylineName } from "./byline-name"

describe("BylineName", () => {
  it("shows who an agent acted for in a pill when the name takes focus", async () => {
    const user = userEvent.setup()
    render(<BylineName name="Observer" acting="Asked by Priya" />)
    expect(screen.getByText("Observer")).toBeVisible()
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument()
    await user.tab()
    const trigger = screen.getByText("Observer").parentElement
    expect(trigger).toHaveFocus()
    expect(trigger).toHaveTextContent("Observer, Asked by Priya")
    expect(
      await screen.findByText("Asked by Priya", {
        selector: "[data-slot=tooltip-content]",
      })
    ).toBeVisible()
  })

  it("is plain text when a person acted themselves", async () => {
    const user = userEvent.setup()
    render(<BylineName name="Priya" acting={null} />)
    await user.tab()
    expect(screen.getByText("Priya")).not.toHaveFocus()
    expect(document.body).toHaveFocus()
  })
})
