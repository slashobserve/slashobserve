import {
  useMemo,
  useRef,
  useState,
  type ReactElement,
  type ReactNode,
} from "react"
import { Link, useRouteContext } from "@tanstack/react-router"
import {
  BotIcon,
  FileTextIcon,
  GitPullRequestArrowIcon,
  HouseIcon,
  LockIcon,
  PanelsTopLeftIcon,
  PinIcon,
  PlusIcon,
  UsersIcon,
  type LucideIcon,
} from "lucide-react"

import { loadProblemText } from "@/api/errors"
import { DataGrid, type DataGridColumn } from "@/components/data-grid/data-grid"
import { TruncatedText } from "@/components/data-grid/truncated-text"
import { EmptyState } from "@/components/empty-state"
import { FilterToolbar } from "@/components/filter-toolbar"
import { LoadProblem } from "@/components/load-problem"
import { PageHeader } from "@/components/page-header"
import { Pager } from "@/components/pager"
import { RelativeTime } from "@/components/relative-time"
import { SearchField } from "@/components/search-field"
import { Button, buttonVariants } from "@/components/ui/button"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Skeleton } from "@/components/ui/skeleton"
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { dashboardLink, observationLink, proposalLink } from "@/lib/links"
import {
  offsetPageState,
  pagingOf,
  pagingSearch,
  type PageSize,
} from "@/lib/paging"
import { isOneOf } from "@/lib/parse"
import { roleAtLeast } from "@/lib/roles"
import { cn } from "@/lib/utils"
import { savedAgentLink } from "@/studio/state"

import { ChatRenameForm, ChatRowMenu, chatRowId } from "./chat-row-menu"
import {
  aboutKindLabels,
  aboutLabel,
  dashboardChoices,
  readersLabel,
  threadsText,
} from "./chat-rows"
import { chatTarget } from "./chat-target"
import { useChats, type Chat } from "./chats-queries"
import {
  chatAbouts,
  chatVisibilities,
  type ChatAbout,
  type ChatsSearch,
  type ChatVisibility,
} from "./chats-search"
import { ParticipantMarks } from "./participant-marks"

type Props = {
  search: ChatsSearch
  onSearch: (next: ChatsSearch) => void
}

const skeletonRows = 3
const anything = "any"
const kindPrefix = "kind:"
const dashboardPrefix = "dashboard:"
const allVisibilities = "all"

const aboutIcons: Record<Chat["subject"]["kind"], LucideIcon> = {
  home: HouseIcon,
  dashboard: PanelsTopLeftIcon,
  observation: FileTextIcon,
  proposal: GitPullRequestArrowIcon,
  agent: BotIcon,
}

const scopeButtonClass =
  "h-6 rounded-[4px] border border-transparent px-2.5 text-13 text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring aria-pressed:border-border aria-pressed:bg-card aria-pressed:font-medium aria-pressed:text-foreground narrow:h-11"

export function ChatsPage({ search, onSearch }: Props) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const admin = roleAtLeast(principal.role, "admin")
  const everyone = admin && search.scope === "all"
  const { page, pageSize: size } = pagingOf(search)
  const filtered =
    search.q !== undefined ||
    search.dashboard !== undefined ||
    search.about !== undefined ||
    search.visibility !== undefined
  const { chats, query } = useChats(
    {
      ...(search.q === undefined ? {} : { q: search.q }),
      ...(search.dashboard === undefined
        ? {}
        : { dashboardId: search.dashboard }),
      ...(search.about === undefined ? {} : { subject: search.about }),
      ...(search.visibility === undefined
        ? {}
        : { visibility: search.visibility }),
      ...(everyone ? { scope: "all" } : {}),
    },
    size,
    page
  )

  const newChat = (
    <Link to="/" className={cn(buttonVariants())}>
      <PlusIcon aria-hidden="true" />
      New chat
    </Link>
  )

  function clearFilters() {
    onSearch({ scope: search.scope })
  }

  function changeFilter(next: ChatsSearch) {
    onSearch({ ...next, page: undefined })
  }

  return (
    <>
      <PageHeader title="Chats" actions={newChat} />
      <FilterToolbar
        label="Chat filters"
        onClear={filtered ? clearFilters : undefined}
      >
        <SearchField
          label="Search chats"
          value={search.q}
          onCommit={(q) => changeFilter({ ...search, q })}
        />
        {admin ? (
          <div
            role="group"
            aria-label="Whose chats"
            className="inline-flex gap-0.5 rounded-control bg-muted p-0.5"
          >
            <button
              type="button"
              aria-pressed={!everyone}
              className={scopeButtonClass}
              onClick={() => changeFilter({ ...search, scope: undefined })}
            >
              Mine
            </button>
            <button
              type="button"
              aria-pressed={everyone}
              className={scopeButtonClass}
              onClick={() => changeFilter({ ...search, scope: "all" })}
            >
              Everyone
            </button>
          </div>
        ) : null}
        <VisibilityTabs
          value={search.visibility}
          onChange={(visibility) => changeFilter({ ...search, visibility })}
        />
        <AboutFilter
          chats={chats}
          dashboard={search.dashboard}
          about={search.about}
          onChange={(next) => changeFilter({ ...search, ...next })}
        />
      </FilterToolbar>
      {query.isError && query.data === undefined ? (
        <LoadProblem
          title="Could not load chats"
          detail={loadProblemText(query.error)}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      ) : query.data === undefined ? (
        <ChatsSkeleton />
      ) : chats.length === 0 && page === 1 ? (
        <div className="rounded-card border bg-background">
          {filtered ? (
            <EmptyState
              title="No chats match these filters."
              action={
                <Button variant="ghost" size="sm" onClick={clearFilters}>
                  Clear filters
                </Button>
              }
            />
          ) : (
            <EmptyState title="No chats yet" action={newChat} />
          )}
        </div>
      ) : (
        <ChatTable
          chats={chats}
          everyone={everyone}
          pager={
            <ChatsPager
              search={search}
              page={page}
              size={size}
              total={query.data.total_count}
              busy={query.isFetching}
            />
          }
        />
      )}
    </>
  )
}

function ChatsPager({
  search,
  page,
  size,
  total,
  busy,
}: {
  search: ChatsSearch
  page: number
  size: PageSize
  total: number
  busy: boolean
}) {
  return (
    <Pager
      state={offsetPageState({ page, pageSize: size, total })}
      noun="chats"
      qualifier=""
      busy={busy}
      navigation={{
        kind: "links",
        search: (nextPage, nextSize) => ({
          ...(search.q === undefined ? {} : { q: search.q }),
          ...(search.dashboard === undefined
            ? {}
            : { dashboard: search.dashboard }),
          ...(search.about === undefined ? {} : { about: search.about }),
          ...(search.visibility === undefined
            ? {}
            : { visibility: search.visibility }),
          ...(search.scope === undefined ? {} : { scope: search.scope }),
          ...pagingSearch(nextPage, nextSize),
        }),
      }}
    />
  )
}

const visibilityLabels: Record<ChatVisibility, string> = {
  private: "Private",
  shared: "Shared",
}

function VisibilityTabs({
  value,
  onChange,
}: {
  value: ChatVisibility | undefined
  onChange: (visibility: ChatVisibility | undefined) => void
}) {
  return (
    <Tabs
      value={value ?? allVisibilities}
      onValueChange={(next) => {
        if (next === allVisibilities) onChange(undefined)
        else if (isOneOf(chatVisibilities, next)) onChange(next)
      }}
    >
      <TabsList aria-label="Who reads">
        <TabsTrigger value={allVisibilities}>All</TabsTrigger>
        {chatVisibilities.map((visibility) => (
          <TabsTrigger key={visibility} value={visibility}>
            {visibilityLabels[visibility]}
          </TabsTrigger>
        ))}
      </TabsList>
    </Tabs>
  )
}

function AboutFilter({
  chats,
  dashboard,
  about,
  onChange,
}: {
  chats: readonly Chat[]
  dashboard: string | undefined
  about: ChatAbout | undefined
  onChange: (next: {
    dashboard: string | undefined
    about: ChatAbout | undefined
  }) => void
}) {
  const items = [
    { value: anything, label: "About: anything" },
    ...chatAbouts.map((kind) => ({
      value: `${kindPrefix}${kind}`,
      label: `About: ${aboutKindLabels[kind].toLowerCase()}`,
    })),
    ...dashboardChoices(chats, dashboard).map((choice) => ({
      value: `${dashboardPrefix}${choice.id}`,
      label: `Dashboard: ${choice.label}`,
    })),
  ]
  const value =
    dashboard !== undefined
      ? `${dashboardPrefix}${dashboard}`
      : about !== undefined
        ? `${kindPrefix}${about}`
        : anything
  return (
    <Select
      items={items}
      value={value}
      onValueChange={(next) => {
        if (next === null) return
        if (next.startsWith(dashboardPrefix)) {
          onChange({
            dashboard: next.slice(dashboardPrefix.length),
            about: undefined,
          })
          return
        }
        const kind = next.slice(kindPrefix.length)
        onChange({
          dashboard: undefined,
          about: isOneOf(chatAbouts, kind) ? kind : undefined,
        })
      }}
    >
      <SelectTrigger aria-label="About" className="w-47.5">
        <SelectValue />
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false} align="start">
        {items.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

function AboutChip({ chat }: { chat: Chat }) {
  const Icon = aboutIcons[chat.subject.kind]
  return (
    <span className="flex min-w-0 items-center gap-1.5 text-muted-foreground">
      <Icon aria-hidden="true" className="size-3.5 flex-none" />
      <TruncatedText>{aboutLabel(chat)}</TruncatedText>
    </span>
  )
}

function ReadersLabel({ chat }: { chat: Chat }) {
  const Icon = chat.visibility === "shared" ? UsersIcon : LockIcon
  return (
    <span className="flex items-center gap-1 whitespace-nowrap text-muted-foreground">
      <Icon aria-hidden="true" className="size-3 flex-none" />
      {readersLabel(chat)}
    </span>
  )
}

const rowActionClass =
  "opacity-0 [.ag-row-hover_&]:opacity-100 [[data-narrow-row]:hover_&]:opacity-100 focus-visible:opacity-100 data-popup-open:opacity-100 [@media(hover:none)]:opacity-100"

function ChatTitle({
  chat,
  everyone,
  renaming,
  onRenamed,
}: {
  chat: Chat
  everyone: boolean
  renaming: boolean
  onRenamed: () => void
}) {
  if (renaming) return <ChatRenameForm request={chat} onDone={onRenamed} />
  return (
    <div className="flex min-w-0 flex-col gap-0.5 py-1.5">
      <ChatLink chat={chat}>
        {chat.pinned_at !== null ? (
          <PinIcon
            aria-label="Pinned"
            className="size-3.5 flex-none text-muted-foreground"
          />
        ) : null}
        <TruncatedText>{chat.title}</TruncatedText>
      </ChatLink>
      {everyone && chat.owner.name !== "" ? (
        <TruncatedText className="text-xs text-muted-foreground">
          {chat.owner.name}
        </TruncatedText>
      ) : null}
    </div>
  )
}

const chatLinkClass =
  "flex min-w-0 items-center gap-1.5 rounded-sm font-medium outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"

function ChatLink({ chat, children }: { chat: Chat; children: ReactNode }) {
  const id = chatRowId(chat.id)
  const target = chatTarget(chat)
  switch (target.kind) {
    case "chat":
      return (
        <Link
          id={id}
          to="/c/$requestId"
          params={{ requestId: target.id }}
          className={chatLinkClass}
        >
          {children}
        </Link>
      )
    case "dashboard":
      return (
        <Link
          id={id}
          {...dashboardLink(target.id, target.title)}
          search={{ tab: "discussion" }}
          className={chatLinkClass}
        >
          {children}
        </Link>
      )
    case "observation":
      return (
        <Link id={id} {...observationLink(target.id)} className={chatLinkClass}>
          {children}
        </Link>
      )
    case "agent":
      return (
        <Link id={id} {...savedAgentLink(target.id)} className={chatLinkClass}>
          {children}
        </Link>
      )
    case "proposal":
      return (
        <Link id={id} {...proposalLink(target.id)} className={chatLinkClass}>
          {children}
        </Link>
      )
  }
}

const chatId = (chat: Chat) => chat.id

function ChatTable({
  chats,
  everyone,
  pager,
}: {
  chats: readonly Chat[]
  everyone: boolean
  pager: ReactElement
}) {
  const table = useRef<HTMLDivElement>(null)
  const [renamingId, setRenamingId] = useState<string | null>(null)
  const columns = useMemo<DataGridColumn<Chat>[]>(
    () => [
      {
        id: "chat",
        header: "Chat",
        minWidth: 240,
        flex: 3,
        autoHeight: true,
        cell: (chat) => (
          <ChatTitle
            chat={chat}
            everyone={everyone}
            renaming={renamingId === chat.id}
            onRenamed={() => setRenamingId(null)}
          />
        ),
      },
      {
        id: "about",
        header: "About",
        minWidth: 160,
        flex: 2,
        cell: (chat) => <AboutChip chat={chat} />,
      },
      {
        id: "readers",
        header: "Who reads",
        width: 140,
        cell: (chat) => <ReadersLabel chat={chat} />,
      },
      {
        id: "threads",
        header: "Threads",
        width: 120,
        cell: (chat) => (
          <span className="whitespace-nowrap text-muted-foreground tabular-nums">
            {threadsText(chat.threads)}
          </span>
        ),
      },
      {
        id: "lastMessage",
        header: "Last message",
        width: 170,
        align: "right",
        cell: (chat) => (
          <span className="flex items-center gap-2 whitespace-nowrap text-muted-foreground">
            <ParticipantMarks participants={chat.participants} />
            <RelativeTime iso={chat.last_turn_at} />
          </span>
        ),
      },
      {
        id: "actions",
        header: "Actions",
        headerCell: () => <span className="sr-only">Actions</span>,
        width: 56,
        action: true,
        cell: (chat) =>
          chat.read_only ||
          chat.visibility === "shared" ||
          renamingId === chat.id ? null : (
            <ChatRowMenu
              request={chat}
              wholeChat
              current={false}
              onRename={() => setRenamingId(chat.id)}
              afterDelete={table}
              className={rowActionClass}
            />
          ),
      },
    ],
    [everyone, renamingId]
  )
  return (
    <DataGrid
      label="Chats"
      ref={table}
      rows={chats}
      columns={columns}
      rowId={chatId}
      pager={pager}
    />
  )
}

function ChatsSkeleton() {
  return (
    <div
      aria-busy="true"
      className="overflow-hidden rounded-card border bg-card"
    >
      {Array.from({ length: skeletonRows }, (_, index) => (
        <Skeleton
          key={index}
          className={cn("h-11 rounded-none", index > 0 && "border-t")}
        />
      ))}
    </div>
  )
}
