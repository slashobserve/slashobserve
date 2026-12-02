import { render, screen } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { FindingMarkdown } from "./finding-markdown"

const image = "![p99 latency](https://charts.example.com/p99.png)"

describe("FindingMarkdown", () => {
  it("shows an agent's image as a link to its address, never loading it", () => {
    const { container } = render(<FindingMarkdown markdown={image} agent />)
    expect(container.querySelector("img")).toBeNull()
    expect(
      screen.getByRole("link", { name: "p99 latency" }).getAttribute("href")
    ).toBe("https://charts.example.com/p99.png")
  })

  it("names an agent's image link by its address when it has no alt text", () => {
    render(
      <FindingMarkdown markdown="![](https://charts.example.com/a.png)" agent />
    )
    expect(
      screen.getByRole("link", { name: "https://charts.example.com/a.png" })
    ).toBeTruthy()
  })

  it("keeps only the alt text of an agent's image with an unsafe address", () => {
    const { container } = render(
      <FindingMarkdown markdown="![chart](javascript:alert(1))" agent />
    )
    expect(container.querySelector("img")).toBeNull()
    expect(screen.queryByRole("link")).toBeNull()
    expect(container.textContent).toBe("chart")
  })

  it("leaves raw HTML out of an agent's text", () => {
    const { container } = render(
      <FindingMarkdown
        markdown={'<img src="https://charts.example.com/a.png"> done'}
        agent
      />
    )
    expect(container.querySelector("img")).toBeNull()
    expect(container.textContent.trim()).toBe("done")
  })

  it("loads a person's image through the asset route", () => {
    const { container } = render(
      <FindingMarkdown markdown={image} agent={false} />
    )
    expect(container.querySelector("img")?.getAttribute("src")).toContain(
      "/api/v1/assets/image?url="
    )
  })
})
