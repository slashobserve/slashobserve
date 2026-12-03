import { readFileSync } from "node:fs"
import { join } from "node:path"

import { expect, type Page } from "@playwright/test"

import type { Spec } from "./api"

const repoRoot = join(import.meta.dirname, "..", "..")

const revisionsApi = /\/api\/v1\/dashboards\/[^/]+\/revisions(\?.*)?$/

const observeRequestApi = /\/api\/v1\/observe\/[^/]+(\?.*)?$/

function readJson(...segments: string[]): unknown {
  return JSON.parse(
    readFileSync(join(repoRoot, ...segments), { encoding: "utf8" })
  )
}

export function fixturePrompt(file: string): string {
  return (readJson("e2e", "fixtures", "llm", file) as { prompt: string }).prompt
}

export function agentSpec(): Spec {
  return (
    readJson("e2e", "fixtures", "api", "dashboard-valid.json") as {
      spec: Spec
    }
  ).spec
}

export function card(page: Page) {
  return page.getByRole("complementary", { name: "Activity" })
}

export function entries(page: Page) {
  return card(page)
    .getByRole("list", { name: "Activity" })
    .locator(":scope > li:not([data-day])")
}

export function entryWith(page: Page, text: string) {
  return entries(page).filter({ hasText: text })
}

export async function holdRequestsRunning(page: Page) {
  let held = true
  await page.route(revisionsApi, async (route) => {
    if (route.request().method() !== "GET" || !held) {
      await route.fallback()
      return
    }
    const response = await route.fetch()
    const body = (await response.json()) as {
      revisions: Record<string, unknown>[]
    }
    body.revisions = body.revisions.map((revision) => ({
      ...revision,
      status: "running",
      attempts: 1,
      error: null,
      result_version: null,
      finished_at: null,
    }))
    await route.fulfill({ response, json: body })
  })
  await page.route(observeRequestApi, async (route) => {
    if (route.request().method() !== "GET" || !held) {
      await route.fallback()
      return
    }
    const response = await route.fetch()
    const body = (await response.json()) as {
      request: Record<string, unknown>
    }
    body.request = { ...body.request, status: "running", state: "running" }
    await route.fulfill({ response, json: body })
  })
  return () => {
    held = false
  }
}

export async function mergeProposalFromActivity(
  page: Page,
  version: number,
  timeout: number
) {
  const proposal = entries(page).filter({ hasText: "proposed a change" })
  await expect(proposal).toHaveCount(1, { timeout })
  await proposal.getByRole("link").first().click()
  await page.getByRole("button", { name: "Merge", exact: true }).click()
  await expect(page.getByText(`Merged as version ${version}`)).toBeVisible()
}
