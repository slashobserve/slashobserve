import type { ReactNode } from "react"
import { Link, useNavigate } from "@tanstack/react-router"

import { agentRunLink, chatThreadLink } from "@/lib/links"

type Props = {
  chatId: string
  messageId: string
  savedAgentId: string | undefined
  className?: string
  "aria-label"?: string
  title?: string
  children: ReactNode
}

export function MessageThreadLink({
  chatId,
  messageId,
  savedAgentId,
  children,
  ...rest
}: Props) {
  if (savedAgentId === undefined) {
    return (
      <Link {...chatThreadLink(chatId, messageId)} {...rest}>
        {children}
      </Link>
    )
  }
  return (
    <Link {...agentRunLink(savedAgentId, messageId)} {...rest}>
      {children}
    </Link>
  )
}

export function useOpenThread(
  chatId: string,
  savedAgentId: string | undefined
) {
  const navigate = useNavigate()
  return (messageId: string) => {
    if (savedAgentId === undefined) {
      void navigate(chatThreadLink(chatId, messageId))
    } else {
      void navigate(agentRunLink(savedAgentId, messageId))
    }
  }
}
