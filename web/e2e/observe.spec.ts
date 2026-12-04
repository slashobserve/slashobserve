import { fixturePrompt } from "./activity"
import { reachDashboard } from "./builds"
import { expectPanelsReady, panel } from "./dashboards"
import { expect, test } from "./fixtures"

test("/observe turns a prompt into a verified dashboard", async ({ page }) => {
  await page.goto("/")
  await page
    .getByRole("textbox", { name: "Message the agent" })
    .fill(fixturePrompt("observe-red-metrics.json"))
  await page.getByRole("button", { name: "Send", exact: true }).click()

  await reachDashboard(page)
  for (const title of [
    "Request rate by route",
    "Requests by status",
    "p99 latency by route",
  ]) {
    await expect(panel(page, title)).toBeVisible()
  }
  await expectPanelsReady(page)
})
