import { useRef, useState } from "react"
import { SmilePlusIcon } from "lucide-react"
import type { QueryKey } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import { cn } from "@/lib/utils"

import { useReactToMessage, type Reaction } from "./reaction-queries"

const reactionChoices = ["👍", "👎", "❤️", "🎉", "👀", "🚀"] as const

function reactedBy(reaction: Reaction): string {
  const names = reaction.actors.map((actor) => actor.name)
  return names.length === 0 ? "" : `, ${names.join(", ")}`
}

export function MessageReactions({
  messageId,
  reactions,
  queryKey,
}: {
  messageId: string
  reactions: readonly Reaction[]
  queryKey: QueryKey
}) {
  const react = useReactToMessage(queryKey)
  const [picking, setPicking] = useState(false)
  const add = useRef<HTMLButtonElement>(null)
  const set = (reaction: Reaction | undefined, emoji: string, on: boolean) => {
    if (react.isPending) return
    const removesChip = !on && reaction?.count === 1
    react.mutate(
      { messageId, emoji, on },
      { onSuccess: () => (removesChip ? add.current?.focus() : undefined) }
    )
  }

  return (
    <span className="flex flex-wrap items-center gap-1">
      {reactions.map((reaction) => (
        <Button
          key={reaction.emoji}
          type="button"
          variant="outline"
          size="xs"
          aria-pressed={reaction.mine}
          aria-label={`${reaction.count} reacted ${reaction.emoji}${reactedBy(reaction)}`}
          aria-disabled={react.isPending}
          className={cn(reaction.mine && "border-primary bg-muted")}
          onClick={() => set(reaction, reaction.emoji, !reaction.mine)}
        >
          <span aria-hidden="true">{reaction.emoji}</span>
          <span className="tabular-nums">{reaction.count}</span>
        </Button>
      ))}
      <Popover open={picking} onOpenChange={setPicking}>
        <PopoverTrigger
          render={
            <Button
              ref={add}
              type="button"
              size="icon-xs"
              aria-label="Add a reaction"
              title="Add a reaction"
            />
          }
        >
          <SmilePlusIcon aria-hidden="true" />
        </PopoverTrigger>
        <PopoverContent
          align="start"
          aria-label="Reactions"
          className="w-auto flex-row gap-0.5 p-1"
        >
          {reactionChoices.map((emoji) => {
            const mine = reactions.some((r) => r.emoji === emoji && r.mine)
            return (
              <Button
                key={emoji}
                type="button"
                size="icon-sm"
                aria-pressed={mine}
                aria-disabled={react.isPending}
                aria-label={mine ? `Remove ${emoji}` : `React with ${emoji}`}
                onClick={() => {
                  if (react.isPending) return
                  set(
                    reactions.find((reaction) => reaction.emoji === emoji),
                    emoji,
                    !mine
                  )
                  setPicking(false)
                }}
              >
                <span aria-hidden="true">{emoji}</span>
              </Button>
            )
          })}
        </PopoverContent>
      </Popover>
    </span>
  )
}
