import { useQuery } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"

import { loadProblemText } from "@/api/errors"
import { RelativeTime, useNow } from "@/components/relative-time"
import { StatusLabel } from "@/components/status-label"
import { DataGrid, type DataGridColumn } from "@/components/data-grid/data-grid"
import { LoadProblem } from "@/components/load-problem"
import { Pager } from "@/components/pager"
import { Skeleton } from "@/components/ui/skeleton"
import { offsetPageState, pagingSearch, type PageSize } from "@/lib/paging"
import { initials } from "@/shell/initials"

import { isDeactivated } from "./person-lifecycle"
import { PersonMenu } from "./person-menu"
import { usersPageQuery, type User } from "./queries"
import { PersonRole } from "./role-select"
import { isOnline } from "./sign-in-policy"
import { SignOutEverywhereButton } from "./sign-out-everywhere-button"

function personId(user: User): string {
  return user.id
}

const actionsWidth = 220
const dashboardsShownFrom = 972
const keysShownFrom = 1064

function peopleColumns(now: number, selfId: string): DataGridColumn<User>[] {
  return [
    {
      id: "name",
      header: "Name",
      minWidth: 150,
      autoHeight: true,
      cell: (user) => (
        <span className="flex min-w-0 items-center gap-2.5 py-2">
          <span
            aria-hidden="true"
            className="grid size-[26px] flex-none place-items-center rounded-full border text-[11px] font-semibold"
          >
            {initials(user.name, user.email)}
          </span>
          <span className="min-w-0 font-medium wrap-anywhere">{user.name}</span>
        </span>
      ),
    },
    {
      id: "email",
      header: "Email",
      minWidth: 170,
      flex: 2,
      cell: (user) => (
        <span
          className="block min-w-0 truncate text-muted-foreground"
          title={user.email}
        >
          {user.email}
        </span>
      ),
    },
    {
      id: "role",
      header: "Role",
      minWidth: 190,
      flex: 1.5,
      autoHeight: true,
      cell: (user) => (
        <div className="min-w-0 py-2">
          <PersonRole person={user} />
        </div>
      ),
    },
    {
      id: "dashboards",
      header: "Dashboards",
      align: "right",
      width: 104,
      hideBelow: dashboardsShownFrom,
      cell: (user) => user.dashboard_count,
    },
    {
      id: "keys",
      header: "API keys",
      align: "right",
      width: 92,
      hideBelow: keysShownFrom,
      cell: (user) => user.key_count,
    },
    {
      id: "lastActive",
      header: "Last active",
      minWidth: 130,
      cell: (user) =>
        isDeactivated(user) ? (
          <StatusLabel tone="none">
            Deactivated
            {user.deactivated_by !== null ? ` by ${user.deactivated_by}` : null}
          </StatusLabel>
        ) : user.id === selfId || isOnline(user.last_seen_at, now) ? (
          <StatusLabel tone="ok">Online now</StatusLabel>
        ) : (
          <span className="text-muted-foreground">
            <RelativeTime iso={user.last_seen_at} />
          </span>
        ),
    },
    {
      id: "actions",
      header: "Actions",
      action: true,
      align: "right",
      width: actionsWidth,
      cell: (user) => (
        <span className="inline-flex items-center justify-end gap-2">
          {isDeactivated(user) ? null : <SignOutEverywhereButton user={user} />}
          <PersonMenu user={user} />
        </span>
      ),
    },
  ]
}

export function PeopleTable({
  page,
  pageSize,
}: {
  page: number
  pageSize: PageSize
}) {
  const query = useQuery(usersPageQuery(page, pageSize))
  const now = useNow()
  const { principal } = useRouteContext({ from: "/_authed" })

  if (query.isPending) {
    return (
      <div className="flex flex-col gap-3" aria-busy="true">
        {[0, 1, 2].map((index) => (
          <Skeleton key={index} className="h-10 w-full" />
        ))}
      </div>
    )
  }

  if (query.data === undefined) {
    return (
      <LoadProblem
        title="Could not load people"
        detail={loadProblemText(query.error)}
        retrying={query.isFetching}
        onRetry={() => void query.refetch()}
      />
    )
  }

  const total = query.data.total_count
  if (total === 0) {
    return (
      <p className="py-16 text-center text-sm text-muted-foreground">
        Nobody has signed in yet.
      </p>
    )
  }

  return (
    <DataGrid
      label="People"
      rows={query.data.users}
      columns={peopleColumns(now, principal.id)}
      rowId={personId}
      rowAttributes={(user) => ({ "data-user-id": user.id })}
      pager={
        <Pager
          state={offsetPageState({ page, pageSize, total })}
          noun="people"
          qualifier=""
          busy={query.isFetching}
          navigation={{ kind: "links", search: pagingSearch }}
        />
      }
    />
  )
}
