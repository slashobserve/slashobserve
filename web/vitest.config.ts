import { resolve } from "node:path"
import { defineConfig } from "vitest/config"

process.env.TZ = "UTC"

const sharedSpecDir = resolve(import.meta.dirname, "../spec")

export default defineConfig({
  resolve: {
    alias: { "@": resolve(import.meta.dirname, "./src") },
  },
  server: {
    fs: { allow: [import.meta.dirname, sharedSpecDir] },
  },
  test: {
    environment: "happy-dom",
    include: ["src/**/*.test.{ts,tsx}"],
    setupFiles: ["src/test/setup.ts"],
    coverage: {
      provider: "v8",
      reporter: ["text-summary", "json-summary"],
      exclude: ["src/**/*.gen.ts", "src/test/**"],
      thresholds: { statements: 91, branches: 84, functions: 90, lines: 92 },
    },
  },
})
