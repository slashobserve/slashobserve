import { act } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vitest"

type Preferences = typeof import("./preferences")

let preferences: Preferences

beforeEach(async () => {
  localStorage.clear()
  vi.resetModules()
  preferences = await import("./preferences")
})

describe("preferences", () => {
  it.each([
    [null, "browser"],
    ["utc", "utc"],
    ["Asia/Tokyo", "Asia/Tokyo"],
    ["Nowhere/Land", "browser"],
  ])("reads the stored zone %j as %j", (raw, zone) => {
    expect(preferences.parseStoredTimeZone(raw)).toBe(zone)
  })

  it("stores a chosen zone and forgets the browser default", () => {
    const { usePreferences, timeZoneKey } = preferences
    act(() => usePreferences.getState().setTimeZone("Asia/Tokyo"))
    expect(usePreferences.getState().timeZone).toBe("Asia/Tokyo")
    expect(localStorage.getItem(timeZoneKey)).toBe("Asia/Tokyo")
    act(() => usePreferences.getState().setTimeZone("Nowhere/Land"))
    expect(usePreferences.getState().timeZone).toBe("Asia/Tokyo")
    act(() => usePreferences.getState().setTimeZone("browser"))
    expect(localStorage.getItem(timeZoneKey)).toBeNull()
  })

  it("starts from the stored zone", async () => {
    localStorage.setItem("slashobserve-time-zone", "utc")
    vi.resetModules()
    preferences = await import("./preferences")
    expect(preferences.usePreferences.getState().timeZone).toBe("utc")
  })

  it.each([
    ["browser", undefined, undefined],
    ["utc", "utc", "UTC"],
    ["Asia/Tokyo", "Asia/Tokyo", "Asia/Tokyo"],
  ])("turns the preference %j into a zone", (zone, preferred, display) => {
    expect(preferences.preferredZone(zone)).toBe(preferred)
    expect(preferences.preferredDisplayZone(zone)).toBe(display)
  })
})
