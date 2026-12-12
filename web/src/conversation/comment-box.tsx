import { useId, type ReactNode } from "react"
import { ChartLineIcon } from "lucide-react"

import { Checkbox } from "@/components/ui/checkbox"
import { Label } from "@/components/ui/label"
import { cn } from "@/lib/utils"

import { agentsFailedText, type CommentAsk } from "./comment-ask"
import { ResponderPicker } from "./responder-menu"

export function CommentContext({ text }: { text: string }) {
  return (
    <p className="flex items-center gap-1.5 px-3 pt-2.5 text-xs text-muted-foreground">
      <ChartLineIcon aria-hidden="true" className="size-3 flex-none" />
      <span className="min-w-0">{text}</span>
    </p>
  )
}

function AskControls({ ask }: { ask: CommentAsk }) {
  const id = useId()
  return (
    <span
      className={cn(
        "inline-flex items-center gap-2 pl-1 text-13",
        ask.on ? "text-foreground" : "text-muted-foreground"
      )}
    >
      <Checkbox
        id={id}
        checked={ask.on}
        disabled={!ask.tickable}
        onCheckedChange={ask.setTicked}
      />
      <Label htmlFor={id} className="text-13 font-normal">
        Ask
      </Label>
      {ask.picker.current === null ? null : (
        <ResponderPicker state={ask.picker} variant="comment" />
      )}
    </span>
  )
}

export function CommentFooter({
  ask,
  children,
}: {
  ask: CommentAsk | null
  children: ReactNode
}) {
  return (
    <div className="flex items-center gap-1 py-0.5 pr-1.5 pl-2">
      {ask?.shown === true ? <AskControls ask={ask} /> : null}
      {ask?.state === "failed" ? (
        <span role="status" className="pl-1 text-xs text-muted-foreground">
          {agentsFailedText}
        </span>
      ) : null}
      <span className="flex-1" />
      {children}
    </div>
  )
}
