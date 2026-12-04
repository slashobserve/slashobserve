import { act, renderHook } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vitest"

type Theme = typeof import("./theme")

let theme: Theme

beforeEach(async () => {
  vi.resetModules()
  localStorage.clear()
  document.documentElement.className = ""
  theme = await import("./theme")
})

describe("useTheme", () => {
  it("follows the system until a theme is chosen and stores the choice", () => {
    const { result } = renderHook(() => theme.useTheme())
    expect(result.current.preference).toBe("system")
    act(() => result.current.setPreference("dark"))
    expect(result.current.resolved).toBe("dark")
    expect(localStorage.getItem("slashobserve-theme")).toBe("dark")
    expect(document.documentElement.classList.contains("dark")).toBe(true)
    expect(document.documentElement.style.colorScheme).toBe("dark")
    act(() => result.current.setPreference("system"))
    expect(localStorage.getItem("slashobserve-theme")).toBeNull()
  })

  it("reads a stored theme and follows another tab's change", async () => {
    localStorage.setItem("slashobserve-theme", "dark")
    vi.resetModules()
    theme = await import("./theme")
    const { result } = renderHook(() => theme.useTheme())
    expect(result.current.preference).toBe("dark")
    localStorage.setItem("slashobserve-theme", "light")
    act(() => {
      window.dispatchEvent(
        new StorageEvent("storage", { key: "other", storageArea: localStorage })
      )
    })
    expect(result.current.preference).toBe("dark")
    act(() => {
      window.dispatchEvent(
        new StorageEvent("storage", {
          key: "slashobserve-theme",
          storageArea: localStorage,
        })
      )
    })
    expect(result.current.preference).toBe("light")
  })

  it("holds the light theme until released", () => {
    const { result } = renderHook(() => theme.useTheme())
    act(() => result.current.setPreference("dark"))
    let release = () => {}
    act(() => {
      release = theme.holdLightTheme()
    })
    expect(result.current.resolved).toBe("light")
    expect(document.documentElement.classList.contains("dark")).toBe(false)
    act(() => release())
    expect(result.current.resolved).toBe("dark")
  })

  it("knows its choices", () => {
    expect(theme.themeChoices.map((choice) => choice.value)).toEqual([
      "light",
      "dark",
      "system",
    ])
    expect(theme.isThemePreference("dark")).toBe(true)
    expect(theme.isThemePreference("blue")).toBe(false)
  })
})
