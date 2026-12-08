import { cva } from "class-variance-authority"

import { countText, overlayCountCap } from "@/lib/text"
import { cn } from "@/lib/utils"

const countVariants = cva(
  "inline-flex h-[18px] min-w-[18px] shrink-0 items-center justify-center rounded-full border border-transparent px-[5px] text-[11px] leading-none font-semibold whitespace-nowrap tabular-nums",
  {
    variants: {
      tone: {
        neutral: "bg-muted text-muted-foreground",
        unread: "bg-primary text-primary-foreground",
      },
      placement: {
        inline: "ml-1.5 align-middle",
        overlay:
          "absolute bottom-full left-full -translate-x-1 translate-y-1 ring-2 ring-background",
      },
      selected: {
        true: "border-border bg-background",
        false: "",
      },
    },
    defaultVariants: { tone: "neutral", placement: "inline", selected: false },
  }
)

type Props = {
  value: number
  tone?: "neutral" | "unread"
  placement?: "inline" | "overlay"
  selected?: boolean
  more?: boolean
  className?: string
}

export function Count({
  value,
  tone = "neutral",
  placement = "inline",
  selected = false,
  more = false,
  className,
}: Props) {
  const overlay = placement === "overlay"
  if (value <= 0 && (overlay || tone === "unread")) return null
  return (
    <span
      data-slot="count"
      aria-hidden={overlay ? "true" : undefined}
      className={cn(
        countVariants({
          tone,
          placement,
          selected: selected && tone === "neutral",
        }),
        className
      )}
    >
      {overlay
        ? countText(value, { cap: overlayCountCap })
        : countText(value, { more })}
    </span>
  )
}
