import { useId, useState } from "react"

import { CopyButton } from "@/components/copy-button"
import { cn } from "@/lib/utils"
import { privateChatText } from "@/observe/run-words"

import { isLongPrompt } from "./prompt-length"

type Variant = "bubble" | "title"

export function PromptBubble({
  prompt,
  variant = "bubble",
}: {
  prompt: string | null
  variant?: Variant
}) {
  if (prompt === null) {
    return (
      <div
        className={cn(
          "text-sm text-muted-foreground",
          variant === "bubble" &&
            "max-w-[80%] self-end rounded-xl border px-3.5 py-2.5"
        )}
      >
        {privateChatText}
      </div>
    )
  }
  return <ReadablePrompt prompt={prompt} variant={variant} />
}

function ReadablePrompt({
  prompt,
  variant,
}: {
  prompt: string
  variant: Variant
}) {
  const bodyId = useId()
  const [expanded, setExpanded] = useState(false)
  const long = isLongPrompt(prompt)
  const title = variant === "title"
  return (
    <div
      className={cn(
        "group/bubble flex flex-col gap-1",
        title ? "items-start" : "max-w-[80%] items-end self-end"
      )}
    >
      <div
        id={bodyId}
        className={cn(
          "w-full wrap-anywhere whitespace-pre-wrap",
          title
            ? "text-[15px] font-medium"
            : "rounded-xl border px-3.5 py-2.5 text-sm",
          long && !expanded && "line-clamp-6"
        )}
      >
        {prompt}
      </div>
      <div className="flex items-center gap-2">
        {long ? (
          <button
            type="button"
            aria-expanded={expanded}
            aria-controls={bodyId}
            className="rounded-sm text-xs text-muted-foreground underline outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            onClick={() => setExpanded(!expanded)}
          >
            {expanded ? "Show less" : "Show the whole message"}
          </button>
        ) : null}
        <CopyButton
          text={prompt}
          label="Copy message"
          variant="ghost"
          size="icon-xs"
          className="opacity-0 group-focus-within/bubble:opacity-100 group-hover/bubble:opacity-100 [@media(hover:none)]:opacity-100"
        />
      </div>
    </div>
  )
}
