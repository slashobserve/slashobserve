import { roleAtLeast, type Role } from "@/lib/roles"

export type SettingsSectionId =
  | "general"
  | "sign-in"
  | "outbound-access"
  | "agents-and-models"
  | "grafana"
  | "webhooks"
  | "about"

type SettingsSection = { id: SettingsSectionId; label: string }

export type SettingsGroup = {
  label: string | null
  sections: readonly SettingsSection[]
}

export type SettingsPanel =
  | { kind: "grafana-add" }
  | { kind: "model-provider-add" }
  | { kind: "webhook-add" }
  | { kind: "webhook-edit"; webhookId: string }

const signIn: SettingsSection = { id: "sign-in", label: "Sign-in" }
const outboundAccess: SettingsSection = {
  id: "outbound-access",
  label: "Outbound access",
}
const aboutGroup: SettingsGroup = {
  label: null,
  sections: [{ id: "about", label: "About this server" }],
}

const memberGroups: readonly SettingsGroup[] = [
  { label: null, sections: [signIn] },
  aboutGroup,
]

const editorGroups: readonly SettingsGroup[] = [
  { label: null, sections: [signIn, outboundAccess] },
  aboutGroup,
]

const adminGroups: readonly SettingsGroup[] = [
  {
    label: null,
    sections: [
      { id: "general", label: "General" },
      signIn,
      { id: "agents-and-models", label: "Agents and models" },
      outboundAccess,
    ],
  },
  {
    label: "Integrations",
    sections: [
      { id: "grafana", label: "Grafana" },
      { id: "webhooks", label: "Webhooks" },
    ],
  },
  aboutGroup,
]

const auditLogHash = "audit-log"
const mcpSourcesHash = "mcp-sources"

export function isMovedAuditLog(hash: string): boolean {
  return hash === auditLogHash
}

export function isMovedMCPSources(hash: string): boolean {
  return hash === mcpSourcesHash
}

const preferenceHashes = new Set([
  "appearance",
  "home-dashboard",
  "connected-agents",
])

export function isMovedPreference(hash: string): boolean {
  return preferenceHashes.has(hash)
}

function groupsOf(role: Role): readonly SettingsGroup[] {
  if (roleAtLeast(role, "admin")) return adminGroups
  return roleAtLeast(role, "editor") ? editorGroups : memberGroups
}

export function settingsGroups(
  role: Role,
  builtinAgent: boolean
): readonly SettingsGroup[] {
  const groups = groupsOf(role)
  if (builtinAgent) return groups
  return groups.map((group) => ({
    ...group,
    sections: group.sections.map((section) =>
      section.id === "agents-and-models"
        ? { ...section, label: "Agents" }
        : section
    ),
  }))
}

const renamedSections: Record<string, SettingsSectionId> = {
  workspace: "general",
  server: "about",
  agent: "agents-and-models",
  "agent-access": "agents-and-models",
  models: "agents-and-models",
  "grafana-connection": "grafana",
}

function sectionsOf(groups: readonly SettingsGroup[]) {
  return groups.flatMap((group) => group.sections)
}

export function selectedSection(
  groups: readonly SettingsGroup[],
  hash: string
): SettingsSection {
  const id = renamedSections[hash] ?? hash
  const sections = sectionsOf(groups)
  return sections.find((section) => section.id === id) ?? sections[0] ?? signIn
}

export type SectionNotice = { hash: string; adminOnly: boolean }

export function sectionNotice(
  groups: readonly SettingsGroup[],
  hash: string
): SectionNotice | null {
  if (hash === "") return null
  const id = renamedSections[hash] ?? hash
  const known = (list: readonly SettingsGroup[]) =>
    sectionsOf(list).some((section) => section.id === id)
  if (known(groups)) return null
  return { hash, adminOnly: known(adminGroups) }
}

export function settingsPanel(
  section: SettingsSectionId,
  search: { panel?: string | undefined; webhook?: string | undefined }
): SettingsPanel | null {
  if (section === "grafana" && search.panel === "grafana-add") {
    return { kind: "grafana-add" }
  }
  if (
    section === "agents-and-models" &&
    search.panel === "model-provider-add"
  ) {
    return { kind: "model-provider-add" }
  }
  if (section !== "webhooks") return null
  if (search.panel === "webhook-add") return { kind: "webhook-add" }
  if (
    search.panel === "webhook-edit" &&
    search.webhook !== undefined &&
    search.webhook !== ""
  ) {
    return { kind: "webhook-edit", webhookId: search.webhook }
  }
  return null
}
