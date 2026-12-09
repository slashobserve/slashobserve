import { useId, type ComponentProps, type ReactNode } from "react"
import { Link } from "@tanstack/react-router"

import { Button, buttonVariants } from "@/components/ui/button"
import { cn } from "@/lib/utils"

type Props = {
  title: string
  action?: ReactNode
  children: ReactNode
}

type ListQuery = {
  isError: boolean
  isFetching: boolean
  fetchStatus: "fetching" | "paused" | "idle"
  refetch: () => unknown
}

type ListProps<T> = {
  title: string
  action?: ReactNode
  items: readonly T[] | undefined
  query?: ListQuery
  getKey: (item: T) => string
  renderRow: (item: T) => ReactNode
  errorText?: string
}

const actionClass = cn(buttonVariants({ variant: "ghost", size: "sm" }))

export const rowLinkClass =
  "flex w-full items-center gap-3 rounded-control px-3 py-2 text-left outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring narrow:min-h-11 narrow:px-0"

const offlineText =
  "You are offline. This list loads when the connection is back."

export function HomeSection({ title, action, children }: Props) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="flex flex-col gap-0.5">
      <div className="flex min-h-8 items-center">
        <h2 id={id} className="flex-1 text-[13px] font-medium">
          {title}
        </h2>
        {action}
      </div>
      <div className="-mx-3 narrow:mx-0">{children}</div>
    </section>
  )
}

export function SectionLink({
  className,
  ...props
}: ComponentProps<typeof Link>) {
  return <Link className={cn(actionClass, className)} {...props} />
}

export function SectionButton({
  className,
  ...props
}: ComponentProps<"button">) {
  return (
    <button type="button" className={cn(actionClass, className)} {...props} />
  )
}

function Note({ children }: { children: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center gap-3 px-3 py-2 narrow:px-0">
      {children}
    </div>
  )
}

export function HomeList<T>({
  title,
  action,
  items,
  query,
  getKey,
  renderRow,
  errorText = "",
}: ListProps<T>) {
  const offline = items === undefined && query?.fetchStatus === "paused"
  const failed = items === undefined && query?.isError === true
  if (!offline && !failed && (items === undefined || items.length === 0)) {
    return null
  }
  return (
    <HomeSection title={title} action={action}>
      {offline ? (
        <Note>
          <p className="text-xs text-muted-foreground">{offlineText}</p>
        </Note>
      ) : failed ? (
        <Note>
          <p className="text-xs text-muted-foreground">{errorText}</p>
          <Button
            variant="outline"
            size="xs"
            disabled={query.isFetching}
            focusableWhenDisabled
            onClick={() => void query.refetch()}
          >
            Retry
          </Button>
        </Note>
      ) : (
        <ul className="flex flex-col">
          {items?.map((item) => (
            <li key={getKey(item)}>{renderRow(item)}</li>
          ))}
        </ul>
      )}
    </HomeSection>
  )
}

export function RowText({
  title,
  titleId,
  meta,
}: {
  title: string
  titleId?: string
  meta: ReactNode
}) {
  return (
    <span className="min-w-0 flex-1">
      <span id={titleId} className="block truncate text-sm">
        {title}
      </span>
      <span className="flex flex-wrap items-center gap-x-1.5 text-xs text-muted-foreground">
        {meta}
      </span>
    </span>
  )
}

export function IconTile({ children }: { children: ReactNode }) {
  return (
    <span
      aria-hidden="true"
      className="grid size-7 flex-none place-items-center rounded-control border text-muted-foreground [&_svg]:size-3.5"
    >
      {children}
    </span>
  )
}
