import type { components } from "@/api/schema.gen"

export type Role = components["schemas"]["Role"]

export const roles: readonly Role[] = ["admin", "editor", "commenter", "viewer"]

export function roleAtLeast(role: Role, min: Role): boolean {
  return roles.indexOf(role) <= roles.indexOf(min)
}

export const roleLabels: Record<Role, string> = {
  admin: "Admin",
  editor: "Editor",
  commenter: "Commenter",
  viewer: "Viewer",
}
