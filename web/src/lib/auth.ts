import * as z from "zod/mini"

import type { Role } from "./roles"
import { apiBase, base } from "./workspace-base"
import {
  agreesWith,
  reduceSession,
  unknownSession,
  type SessionEvent,
} from "./session-state"

export type Principal = {
  kind: "user" | "service_account"
  id: string
  email?: string
  name: string
  role: Role
  install_admin?: boolean
}

export type Session =
  | { authenticated: false }
  | { authenticated: true; principal: Principal | null }

const roleSchema = z.enum(["admin", "editor", "commenter", "viewer"])

const principalFields = {
  kind: z.enum(["user", "service_account"]),
  id: z.string(),
  email: z.exactOptional(z.string()),
  name: z.string(),
  install_admin: z.exactOptional(z.boolean()),
}

const principalSchema = z.object({ ...principalFields, role: roleSchema })

const sessionSchema = z.union([
  z.object({ authenticated: z.literal(false) }),
  z.object({
    authenticated: z.literal(true),
    principal: z.object({
      ...principalFields,
      role: z.union([roleSchema, z.literal("")]),
    }),
  }),
])

const notSignedIn: Session = { authenticated: false }

let cachedSession: Promise<Session> | undefined
let generation = 0
let state = unknownSession

function move(event: SessionEvent) {
  state = reduceSession(state, event)
}

export function signedInPrincipalId(): string | undefined {
  return state.status === "signed_in" ? state.principal.id : undefined
}

export function sessionEnded(): boolean {
  return state.status === "ended"
}

export function getSession(): Promise<Session> {
  if (cachedSession) return cachedSession
  const current = ++generation
  move({ type: "check_started" })
  const pending: Promise<Session> = fetchSession().then(
    (session) => {
      if (generation === current) move({ type: "answered", session })
      return session
    },
    (error: unknown) => {
      if (cachedSession === pending) cachedSession = undefined
      move({ type: "check_failed" })
      throw error
    }
  )
  cachedSession = pending
  return pending
}

export async function refreshSession(): Promise<{
  session: Session
  changed: boolean
}> {
  const current = ++generation
  const session = await fetchSession()
  if (generation !== current) return { session, changed: false }
  const changed = !agreesWith(state, session)
  move({ type: "answered", session })
  cachedSession = Promise.resolve(session)
  return { session, changed }
}

export function invalidateSession(): void {
  generation++
  cachedSession = undefined
}

export function leaveSession(): void {
  move({ type: "left" })
  invalidateSession()
}

async function apiFetch(input: string, init?: RequestInit): Promise<Response> {
  const response = await fetch(input, { credentials: "same-origin", ...init })
  if (response.status === 401) invalidateSession()
  return response
}

function fetchSession(): Promise<Session> {
  return base === "" ? fetchRootSession() : fetchWorkspaceSession()
}

function sessionCheckFailed(response: Response): Error {
  return new Error(`session check failed: ${response.status}`)
}

function unexpectedSession(): Error {
  return new Error("session check failed: unexpected response")
}

async function fetchRootSession(): Promise<Session> {
  const response = await apiFetch("/api/v1/auth/session", {
    headers: { Accept: "application/json" },
  })
  if (!response.ok) throw sessionCheckFailed(response)
  const parsed = z.safeParse(sessionSchema, await response.json())
  if (!parsed.success) throw unexpectedSession()
  if (!parsed.data.authenticated) return notSignedIn
  const { role, ...rest } = parsed.data.principal
  return {
    authenticated: true,
    principal: role === "" ? null : { ...rest, role },
  }
}

async function fetchWorkspaceSession(): Promise<Session> {
  const response = await fetch(`${apiBase}/me`, {
    credentials: "same-origin",
    headers: { Accept: "application/json" },
  })
  if (response.status === 401) return notSignedIn
  if (response.status === 404) return { authenticated: true, principal: null }
  if (!response.ok) throw sessionCheckFailed(response)
  const parsed = z.safeParse(principalSchema, await response.json())
  if (!parsed.success) throw unexpectedSession()
  return { authenticated: true, principal: parsed.data }
}

export async function logout(): Promise<void> {
  const response = await apiFetch("/api/v1/auth/logout", { method: "POST" })
  if (!response.ok) throw new Error(`sign out failed: ${response.status}`)
  move({ type: "left" })
}

export function loginHref(returnTo: string): string {
  return `/api/v1/auth/login?return_to=${encodeURIComponent(returnTo)}`
}
