import { render, screen } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { EditorViewSwitch } from "@/activity/editor-view-switch"
import { InputModeToggle } from "@/ask/input-mode-toggle"

import { segmentedItem, segmentedTrack } from "./segmented"
import { Tabs, TabsList, TabsTrigger } from "./tabs"
import { TooltipProvider } from "./tooltip"

function expectTrack(track: HTMLElement) {
  const classes = track.className.split(" ")
  expect(classes).toContain("h-7")
  expect(classes).toContain("p-0.5")
  expect(classes).toContain("rounded-control")
  expect(classes).toContain("bg-muted")
  expect(classes).toContain("narrow:h-11")
  expect(classes.some((name) => name.startsWith("gap-"))).toBe(false)
}

function expectItem(item: HTMLElement) {
  const classes = item.className.split(" ")
  expect(classes).toContain("h-full")
  expect(classes).toContain("px-2.5")
  expect(classes).toContain("gap-1.5")
  expect(classes).toContain("rounded-segment")
  expect(classes).toContain("text-13")
  expect(classes).toContain("font-medium")
  expect(classes).toContain("text-muted-foreground")
  expect(classes).toContain("data-active:bg-background")
  expect(classes).toContain("data-active:text-foreground")
  expect(classes.some((name) => name.includes("border"))).toBe(false)
  expect(classes.some((name) => name.startsWith("dark:"))).toBe(false)
}

describe("segmented constants", () => {
  it("draw a rounded track without a gap and a borderless rounded item", () => {
    const track = document.createElement("div")
    track.className = segmentedTrack
    expectTrack(track)
    const item = document.createElement("button")
    item.className = segmentedItem
    expectItem(item)
  })

  it("style the active item the same in light and dark", () => {
    expect(segmentedItem).toContain("data-active:bg-background")
    expect(segmentedItem).not.toContain("dark:")
  })
})

describe("Tabs segmented variant", () => {
  it("takes the track and item classes from the shared constants", () => {
    render(
      <Tabs defaultValue="a">
        <TabsList>
          <TabsTrigger value="a">One</TabsTrigger>
          <TabsTrigger value="b">Two</TabsTrigger>
        </TabsList>
      </Tabs>
    )
    expectTrack(screen.getByRole("tablist"))
    for (const tab of screen.getAllByRole("tab")) expectItem(tab)
  })
})

describe("EditorViewSwitch", () => {
  it("uses the shared track and item classes", () => {
    render(<EditorViewSwitch view="editor" onChange={() => {}} />)
    expectTrack(screen.getByRole("radiogroup"))
    for (const radio of screen.getAllByRole("radio")) expectItem(radio)
  })
})

describe("InputModeToggle", () => {
  it("uses the shared track and item classes at the drawn height", () => {
    render(
      <TooltipProvider>
        <InputModeToggle
          mode="ask"
          modes={["ask", "code"]}
          labels={{ ask: "Ask", builder: "Builder", code: "Code" }}
          agentAvailable
          onChange={() => {}}
        />
      </TooltipProvider>
    )
    const track = screen.getByRole("radiogroup")
    expectTrack(track)
    expect(track.className.split(" ")).not.toContain("h-8")
    for (const radio of screen.getAllByRole("radio")) expectItem(radio)
  })
})
