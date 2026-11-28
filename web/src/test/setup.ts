import "@testing-library/jest-dom/vitest"
import { cleanup } from "@testing-library/react"
import { afterEach } from "vitest"

import { loadApiSchemas } from "@/api/schemas"
import { useRevisionsAsked } from "@/conversation/revisions-asked"

// The API schemas load lazily; a test must not wait on that before its first request or stream event.
await loadApiSchemas()

if (typeof document !== "undefined" && !("fonts" in document)) {
  Object.defineProperty(document, "fonts", {
    value: { status: "loaded", ready: Promise.resolve() },
  })
}

if (typeof ResizeObserver === "undefined") {
  globalThis.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
}

afterEach(cleanup)
afterEach(() => useRevisionsAsked.setState(useRevisionsAsked.getInitialState()))
