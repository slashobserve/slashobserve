export type ManageSearch = { from?: string }

export function manageSearch(search: Record<string, unknown>): ManageSearch {
  return typeof search.from === "string" && search.from !== ""
    ? { from: search.from }
    : {}
}
