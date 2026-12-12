import { lineRule, textError } from "@/lib/user-text"

import type { CreateSavedAgent, SavedAgent, UpdateSavedAgent } from "./queries"

const maxNameLength = 120
const maxCostCapUsd = 10000
const maxMonthlyCapUsd = 100000

export type FormState = {
  name: string
  instructions: string
  datasources: string[]
  folders: string[]
  tools: string[]
  tellUsers: string[]
  tellTeams: string[]
  model: string
  effort: string
  budget: string
  monthlyBudget: string
}

export function formOf(agent: SavedAgent): FormState {
  return {
    name: agent.name,
    instructions: agent.instructions,
    datasources: agent.datasource_uids,
    folders: agent.folder_ids,
    tools: agent.tools,
    tellUsers: agent.tell.users.map((p) => p.id),
    tellTeams: agent.tell.teams.map((p) => p.id),
    model: agent.model ?? "",
    effort: agent.effort ?? "",
    budget: String(agent.cost_cap_usd),
    monthlyBudget: String(agent.monthly_cap_usd),
  }
}

function amountOf(text: string, most: number): number | null {
  const value = Number(text)
  const valid =
    text.trim() !== "" && Number.isFinite(value) && value > 0 && value <= most
  return valid ? value : null
}

function budgetOf(text: string): number | null {
  return amountOf(text, maxCostCapUsd)
}

function monthlyBudgetOf(text: string): number | null {
  return amountOf(text, maxMonthlyCapUsd)
}

export type FormField = "name" | "instructions" | "budget" | "monthlyBudget"

export type FormProblem = { field: FormField | null; message: string }

export function budgetProblem(
  budget: string,
  monthlyBudget: string
): FormProblem | null {
  const perRun = budgetOf(budget)
  if (perRun === null) {
    return {
      field: "budget",
      message: `The budget per run is more than $0 and at most $${maxCostCapUsd}.`,
    }
  }
  const monthly = monthlyBudgetOf(monthlyBudget)
  if (monthly === null) {
    return {
      field: "monthlyBudget",
      message: `The budget per month is more than $0 and at most $${maxMonthlyCapUsd}.`,
    }
  }
  if (perRun > monthly) {
    return {
      field: "budget",
      message: "The budget per run cannot be more than the budget per month.",
    }
  }
  return null
}

export function formProblem(form: FormState): FormProblem | null {
  if (form.name.trim() === "") {
    return { field: "name", message: "Give the agent a name." }
  }
  const nameProblem = textError("name", form.name, lineRule(maxNameLength))
  if (nameProblem !== null) return { field: "name", message: nameProblem }
  if (form.instructions.trim() === "") {
    return {
      field: "instructions",
      message: "Say what the agent should watch and when to report.",
    }
  }
  const budget = budgetProblem(form.budget, form.monthlyBudget)
  if (budget !== null) return budget
  if (form.effort !== "" && form.model === "") {
    return { field: null, message: "Pick a model to set an effort." }
  }
  return null
}

function createBody(form: FormState): CreateSavedAgent {
  return {
    name: form.name.trim(),
    instructions: form.instructions.trim(),
    datasource_uids: form.datasources,
    folder_ids: form.folders,
    tools: form.tools,
    tell_user_ids: form.tellUsers,
    tell_team_ids: form.tellTeams,
    cost_cap_usd: budgetOf(form.budget) ?? 1,
    monthly_cap_usd: monthlyBudgetOf(form.monthlyBudget) ?? 50,
    ...(form.model === "" ? {} : { model: form.model }),
    ...(form.effort === "" ? {} : { effort: form.effort }),
  }
}

export function updateBody(form: FormState): UpdateSavedAgent {
  return {
    ...createBody(form),
    model: form.model,
    effort: form.effort,
  }
}

export function toggled(list: readonly string[], item: string): string[] {
  return list.includes(item) ? list.filter((x) => x !== item) : [...list, item]
}
