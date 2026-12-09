import { Pager } from "@/components/pager"
import { offsetPageState } from "@/lib/paging"
import type { ButtonPaging } from "@/components/use-button-paging"

export function ButtonPager({
  paging,
  total,
  noun,
  busy,
}: {
  paging: ButtonPaging
  total: number
  noun: string
  busy: boolean
}) {
  return (
    <Pager
      state={offsetPageState({
        page: paging.page,
        pageSize: paging.pageSize,
        total,
      })}
      noun={noun}
      qualifier=""
      busy={busy}
      navigation={paging.navigation}
    />
  )
}
