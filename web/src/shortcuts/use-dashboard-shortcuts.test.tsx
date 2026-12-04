import { act, render, renderHook, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, describe, expect, it, vi } from "vitest"

import { useHoveredPanel } from "./hovered-panel"
import { ShortcutsHost } from "./shortcuts-dialog"
import { useShortcutsStore } from "./shortcuts-store"
import {
  shortcutPanelId,
  shortcutTarget,
  useDashboardShortcuts,
} from "./use-dashboard-shortcuts"

afterEach(() => {
  useHoveredPanel.setState({ target: null })
  useShortcutsStore.setState({ open: false })
  document.body.replaceChildren()
})

describe("useDashboardShortcuts", () => {
  it("calls the handler of a typed shortcut and prevents the key's default", async () => {
    const edit = vi.fn()
    const refresh = vi.fn()
    renderHook(() => useDashboardShortcuts({ edit, refresh }))
    const user = userEvent.setup()
    await user.keyboard("e")
    await user.keyboard("dr")
    expect(edit).toHaveBeenCalledOnce()
    expect(refresh).toHaveBeenCalledOnce()
    const event = new KeyboardEvent("keydown", { key: "e", cancelable: true })
    window.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
  })

  it("leaves keys alone that have no handler", () => {
    renderHook(() => useDashboardShortcuts({}))
    const event = new KeyboardEvent("keydown", { key: "e", cancelable: true })
    window.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(false)
  })

  it.each([
    ["with a modifier", { ctrlKey: true }],
    ["held down", { repeat: true }],
  ])("ignores a key pressed %s", (_, init) => {
    const edit = vi.fn()
    renderHook(() => useDashboardShortcuts({ edit }))
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "e", ...init }))
    expect(edit).not.toHaveBeenCalled()
  })

  it("ignores keys typed into a field or while a popup is open", async () => {
    const edit = vi.fn()
    renderHook(() => useDashboardShortcuts({ edit }))
    render(<input aria-label="Search" />)
    const user = userEvent.setup()
    await user.type(screen.getByRole("textbox", { name: "Search" }), "e")
    const dialog = document.createElement("div")
    dialog.setAttribute("role", "dialog")
    document.body.append(dialog)
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "e" }))
    expect(edit).not.toHaveBeenCalled()
  })

  it("uses the latest handlers", () => {
    const first = vi.fn()
    const second = vi.fn()
    const { rerender } = renderHook(
      ({ edit }) => useDashboardShortcuts({ edit }),
      {
        initialProps: { edit: first },
      }
    )
    rerender({ edit: second })
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "e" }))
    expect(first).not.toHaveBeenCalled()
    expect(second).toHaveBeenCalledOnce()
  })
})

describe("shortcutTarget", () => {
  it("prefers the hovered panel, then the focused one", () => {
    render(
      <div data-panel-id="p2" data-repeat-of="p1">
        <button>Focus me</button>
      </div>
    )
    expect(shortcutTarget()).toBeNull()
    act(() => screen.getByRole("button").focus())
    expect(shortcutTarget()).toEqual({ id: "p2", copy: true })
    act(() => useHoveredPanel.getState().enter("p1", false))
    expect(shortcutPanelId()).toBe("p1")
    act(() => useHoveredPanel.getState().leave("p9"))
    expect(shortcutPanelId()).toBe("p1")
    act(() => useHoveredPanel.getState().leave("p1"))
    expect(shortcutPanelId()).toBe("p2")
  })
})

describe("ShortcutsHost", () => {
  it("lists every shortcut while open", async () => {
    render(<ShortcutsHost />)
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
    act(() => useShortcutsStore.getState().setOpen(true))
    const dialog = await screen.findByRole("dialog", {
      name: "Keyboard shortcuts",
    })
    expect(dialog).toHaveTextContent("Zoom the time range out")
    expect(dialog).toHaveTextContent("Open the command palette")
    expect(screen.getAllByText("then").length).toBeGreaterThan(0)
    await userEvent.setup().keyboard("{Escape}")
    expect(useShortcutsStore.getState().open).toBe(false)
  })
})
