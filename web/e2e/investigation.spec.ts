import { agentSpec, fixturePrompt } from "./activity"
import { createDashboard, uniqueTitle } from "./api"
import { expect, test } from "./fixtures"

test("an investigation about a dashboard ends in a finding kept as an observation", async ({
  page,
  request,
}) => {
  const title = uniqueTitle("E2E investigated")
  const { id } = await createDashboard(request, { ...agentSpec(), title })

  await page.goto(`/ask?dashboard=${id}`)
  await expect(
    page.getByRole("listitem", { name: `Dashboard: ${title}` })
  ).toBeVisible()
  await page.getByRole("combobox", { name: "Run kind" }).click()
  await page.getByRole("option", { name: "Investigate" }).click()
  await page
    .getByRole("textbox", { name: "Message the agent" })
    .fill(fixturePrompt("ask-p99.json"))
  await page.getByRole("button", { name: "Send", exact: true }).click()

  await expect(page).toHaveURL(/\/c\/[0-9a-f-]{36}$/)
  const conversation = page.getByRole("region", { name: "Conversation" })
  await expect(
    conversation.getByText(
      "The dashboard has no latency panel, so p99 latency is not shown anywhere."
    )
  ).toBeVisible({ timeout: 60_000 })

  await conversation.getByRole("button", { name: "Create observation" }).click()
  await expect(page).toHaveURL(/\/o\/[0-9a-f-]{36}$/)
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "No p99 latency panel yet"
  )
})
