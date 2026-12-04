import { expect, type Page } from "@playwright/test"

const dashboardPage = /\/d\/[0-9a-f-]{36}/

export async function reachDashboard(page: Page, timeout = 90_000) {
  const open = page.getByRole("link", { name: "Open dashboard", exact: true })
  await expect
    .poll(
      async () =>
        dashboardPage.test(page.url()) || (await open.first().isVisible()),
      { timeout }
    )
    .toBe(true)
  if (!dashboardPage.test(page.url())) await open.first().click()
  await expect(page).toHaveURL(dashboardPage)
}
