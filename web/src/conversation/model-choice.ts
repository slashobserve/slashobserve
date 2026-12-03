import { useSyncExternalStore } from "react"
import * as z from "zod/mini"

import { parseJson } from "@/lib/parse"
import { scopedKey } from "@/lib/scoped-storage"
import { useAgentInfo } from "@/observe/queries"

const modelChoiceKey = "slashobserve-chat-model"

type AgentModels = { model: string | null; models?: string[] }

export function allowedModels(agent: AgentModels | undefined): string[] {
  if (agent === undefined || agent.model === null) return []
  const listed = agent.models ?? []
  return listed.length === 0 ? [agent.model] : listed
}

export function effectiveModel(
  stored: string | null,
  models: readonly string[]
): string | null {
  if (stored !== null && models.includes(stored)) return stored
  return models[0] ?? null
}

export function sentModel(
  stored: string | null,
  models: readonly string[]
): string | undefined {
  const model = effectiveModel(stored, models)
  return model === null || model === models[0] ? undefined : model
}

const listeners = new Set<() => void>()
let unsaved: string | null = null

function readStoredModel(): string | null {
  if (unsaved !== null) return unsaved
  const key = scopedKey(modelChoiceKey)
  if (key === null) return null
  try {
    return parseJson(z.string(), localStorage.getItem(key), null)
  } catch {
    return null
  }
}

function saved(model: string): boolean {
  const key = scopedKey(modelChoiceKey)
  if (key === null) return false
  try {
    localStorage.setItem(key, JSON.stringify(model))
    return true
  } catch {
    return false
  }
}

function writeStoredModel(model: string) {
  unsaved = saved(model) ? null : model
  for (const listener of listeners) listener()
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export function useModelChoice(): {
  models: string[]
  model: string | null
  choose: (model: string) => void
} {
  const agent = useAgentInfo()
  const stored = useSyncExternalStore(subscribe, readStoredModel, () => null)
  const models = allowedModels(agent.data)
  return {
    models,
    model: effectiveModel(stored, models),
    choose: writeStoredModel,
  }
}

export function useSentModel(): () => string | undefined {
  const agent = useAgentInfo()
  return () => sentModel(readStoredModel(), allowedModels(agent.data))
}

export function withModel<T extends object>(
  input: T,
  model: string | undefined
): T | (T & { model: string }) {
  return model === undefined ? input : { ...input, model }
}
