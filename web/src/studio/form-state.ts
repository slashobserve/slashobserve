import { lineRule, textError } from "@/lib/user-text"

import type {
  CreateSavedAgent,
  SavedAgent,
  SavedAgentDraft,
  UpdateSavedAgent,
} from "./queries"
import type { CreateTrigger } from "./triggers"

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

export const emptyForm: FormState = {
  name: "",
  instructions: "",
  datasources: [],
  folders: [],
  tools: [],
  tellUsers: [],
  tellTeams: [],
  model: "",
  effort: "",
  budget: "1",
  monthlyBudget: "50",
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

export function formOfDraft(draft: SavedAgentDraft): FormState {
  return {
    ...emptyForm,
    name: draft.name,
    instructions: draft.instructions,
    datasources: draft.datasource_uids,
    folders: draft.folder_ids,
    tools: draft.tools,
    budget: String(draft.cost_cap_usd),
    monthlyBudget: String(draft.monthly_cap_usd),
  }
}

export type DraftExtras = {
  triggers: readonly CreateTrigger[]
  buildNew: boolean
}

export const noExtras: DraftExtras = { triggers: [], buildNew: false }

export function extrasOfDraft(draft: SavedAgentDraft): DraftExtras {
  return { triggers: draft.triggers, buildNew: draft.build_new }
}

export function triggerProblems(
  triggers: readonly CreateTrigger[],
  datasources: readonly string[]
): (string | null)[] {
  return triggers.map((trigger) => {
    const uid = trigger.rule?.datasource_uid
    if (uid === undefined || datasources.length === 0) return null
    return datasources.includes(uid)
      ? null
      : `It reads ${uid}, which this agent does not read. Remove it or add that datasource.`
  })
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
  if (budgetOf(form.budget) === null) {
    return {
      field: "budget",
      message: `The budget per run is more than $0 and at most $${maxCostCapUsd}.`,
    }
  }
  const monthly = monthlyBudgetOf(form.monthlyBudget)
  if (monthly === null) {
    return {
      field: "monthlyBudget",
      message: `The budget per month is more than $0 and at most $${maxMonthlyCapUsd}.`,
    }
  }
  if ((budgetOf(form.budget) ?? 0) > monthly) {
    return {
      field: "budget",
      message: "The budget per run cannot be more than the budget per month.",
    }
  }
  if (form.effort !== "" && form.model === "") {
    return { field: null, message: "Pick a model to set an effort." }
  }
  return null
}

export function createBody(
  form: FormState,
  { triggers, buildNew }: DraftExtras = noExtras
): CreateSavedAgent {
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
    ...(triggers.length === 0 ? {} : { triggers: [...triggers] }),
    ...(buildNew ? { build_new: true } : {}),
  }
}

export function updateBody(form: FormState): UpdateSavedAgent {
  return { ...createBody(form), model: form.model, effort: form.effort }
}

export function toggled(list: readonly string[], item: string): string[] {
  return list.includes(item) ? list.filter((x) => x !== item) : [...list, item]
}
