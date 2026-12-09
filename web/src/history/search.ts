import { firstText } from "@/lib/search"
import { validateBack } from "@/dashboards/search"
import {
  searchPageSize,
  validPage,
  validPageSize,
  type SearchPageSize,
} from "@/lib/paging"

export type HistorySearch = {
  from?: number | undefined
  to?: number | undefined
  back?: string | undefined
  page?: number | undefined
  page_size?: SearchPageSize | undefined
}

export function versionChangesSearch(version: number): {
  from?: number
  to: number
} {
  return version > 1 ? { from: version - 1, to: version } : { to: version }
}

const versionNumber = /^(0|[1-9][0-9]{0,8})$/

function versionParam(value: unknown): number | undefined {
  const text = firstText(value)
  return text !== undefined && versionNumber.test(text)
    ? Number(text)
    : undefined
}

export function validateHistorySearch(
  raw: Record<string, unknown>
): HistorySearch {
  const page = validPage(raw.page)
  return {
    from: versionParam(raw.from),
    to: versionParam(raw.to),
    back: validateBack(raw.back),
    page: page !== undefined && page > 1 ? page : undefined,
    page_size: searchPageSize(validPageSize(raw.page_size)),
  }
}
