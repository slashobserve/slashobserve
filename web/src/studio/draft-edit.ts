import { budgetProblem } from "./form-state"
import type { EditSavedAgentDraft, SavedAgentDraft } from "./queries"
import type { CreateTrigger } from "./triggers"

type Model = { id: string; label: string }

export const serverDefaultModel = "Server default"

export function pickKey(kind: string, id: string): string {
  return `${kind}:${id}`
}

function idsOf(keys: readonly string[], kind: string): string[] {
  const prefix = `${kind}:`
  return keys
    .filter((key) => key.startsWith(prefix))
    .map((key) => key.slice(prefix.length))
}

export function readsOf(draft: SavedAgentDraft): string[] {
  return [
    ...draft.datasource_uids.map((uid) => pickKey("datasource", uid)),
    ...draft.folder_ids.map((id) => pickKey("folder", id)),
  ]
}

export function readsEdit(keys: readonly string[]): EditSavedAgentDraft {
  return {
    datasource_uids: idsOf(keys, "datasource"),
    folder_ids: idsOf(keys, "folder"),
  }
}

export function tellOf(draft: SavedAgentDraft): string[] {
  return [
    ...draft.tell_user_ids.map((id) => pickKey("user", id)),
    ...draft.tell_team_ids.map((id) => pickKey("team", id)),
  ]
}

export function tellEdit(keys: readonly string[]): EditSavedAgentDraft {
  return {
    tell_user_ids: idsOf(keys, "user"),
    tell_team_ids: idsOf(keys, "team"),
  }
}

export function sameKeys(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((key) => b.includes(key))
}

export function budgetEdit(
  perRun: string,
  perMonth: string
): { edit: EditSavedAgentDraft } | { problem: string } {
  const problem = budgetProblem(perRun, perMonth)
  if (problem !== null) return { problem: problem.message }
  return {
    edit: { cost_cap_usd: Number(perRun), monthly_cap_usd: Number(perMonth) },
  }
}

export function modelEdit(model: string, effort: string): EditSavedAgentDraft {
  return { model, effort: model === "" ? "" : effort }
}

function capitalized(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1)
}

export function modelText(
  draft: Pick<SavedAgentDraft, "model" | "effort">,
  models: readonly Model[]
): string {
  if (draft.model === null) return serverDefaultModel
  const label = models.find((model) => model.id === draft.model)?.label
  const name = label ?? draft.model
  return draft.effort === null || draft.effort === ""
    ? name
    : `${name} · ${capitalized(draft.effort)}`
}

export function triggerEdit(
  triggers: readonly CreateTrigger[],
  index: number,
  next: CreateTrigger
): EditSavedAgentDraft {
  return { triggers: triggers.map((t, i) => (i === index ? next : t)) }
}

export function draftStatus(
  draft: Pick<SavedAgentDraft, "number" | "edited_by">
): string {
  return `Draft ${draft.number}${draft.edited_by === undefined ? "" : " · edited by you"} · not saved`
}
