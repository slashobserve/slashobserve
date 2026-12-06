const prefix = "/w/"
const slugPattern = /^[a-z0-9]+(-[a-z0-9]+)*$/
const maxSlugLength = 63

export function baseOf(pathname: string): string {
  if (!pathname.startsWith(prefix)) return ""
  const slug = pathname.slice(prefix.length).split("/", 1)[0] ?? ""
  return slug.length <= maxSlugLength && slugPattern.test(slug)
    ? prefix + slug
    : ""
}

export function apiBaseOf(workspaceBase: string): string {
  return `${workspaceBase}/api/v1`
}

export const base = baseOf(location.pathname)

export const slug = base.slice(prefix.length)

export const apiBase = apiBaseOf(base)

export function leavesBase(path: string, workspaceBase = base): boolean {
  const target = baseOf(path)
  return target !== "" && target !== workspaceBase
}
