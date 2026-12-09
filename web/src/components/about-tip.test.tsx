import { render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { describe, expect, it } from "vitest"

import { AboutTip } from "./about-tip"

describe("AboutTip", () => {
  it("opens its text from the keyboard", async () => {
    const user = userEvent.setup()
    render(
      <AboutTip label="About Chats">
        Only you and Admins can see your chats.
      </AboutTip>
    )
    expect(
      screen.queryByText("Only you and Admins can see your chats.")
    ).not.toBeInTheDocument()
    await user.tab()
    expect(screen.getByRole("button", { name: "About Chats" })).toHaveFocus()
    await user.keyboard("{Enter}")
    expect(
      await screen.findByText("Only you and Admins can see your chats.")
    ).toBeVisible()
  })
})
