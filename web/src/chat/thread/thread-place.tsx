import type { ReactNode } from "react"
import { Link } from "@tanstack/react-router"

export type ThreadPlace =
  | { kind: "chat"; chatId: string; threadId: string }
  | { kind: "agent"; savedAgentId: string }

type PlaceLinkProps = {
  place: ThreadPlace
  to: "back" | "parent" | "expand"
  className?: string | undefined
  "aria-label"?: string | undefined
  title?: string | undefined
  children: ReactNode
}

export function PlaceLink({ place, to, children, ...rest }: PlaceLinkProps) {
  if (place.kind === "agent") {
    return (
      <Link
        to="/agents/saved/$savedAgentId"
        params={{ savedAgentId: place.savedAgentId }}
        {...rest}
      >
        {children}
      </Link>
    )
  }
  const { chatId, threadId } = place
  if (to === "expand") {
    return (
      <Link
        to="/chats/$chatId/t/$threadId"
        params={{ chatId, threadId }}
        search={{ view: "page" }}
        {...rest}
      >
        {children}
      </Link>
    )
  }
  return to === "back" ? (
    <Link
      to="/chats/$chatId"
      params={{ chatId }}
      search={{ message: threadId }}
      {...rest}
    >
      {children}
    </Link>
  ) : (
    <Link to="/chats/$chatId" params={{ chatId }} {...rest}>
      {children}
    </Link>
  )
}
