import { cva } from "class-variance-authority"

import { countText } from "@/lib/text"
import { cn } from "@/lib/utils"

const countVariants = cva(
  "ml-1.5 inline-flex h-[18px] min-w-[18px] shrink-0 items-center justify-center rounded-full border border-transparent px-[5px] align-middle text-[11px] leading-4 font-semibold whitespace-nowrap tabular-nums",
  {
    variants: {
      tone: {
        neutral: "bg-muted text-muted-foreground",
        unread: "bg-primary text-primary-foreground",
      },
      selected: {
        true: "border-border bg-background",
        false: "",
      },
    },
    defaultVariants: { tone: "neutral", selected: false },
  }
)

type Props = {
  value: number
  tone?: "neutral" | "unread"
  selected?: boolean
  more?: boolean
  cap?: number
  className?: string
}

export function Count({
  value,
  tone = "neutral",
  selected = false,
  more = false,
  cap,
  className,
}: Props) {
  if (value <= 0 && tone === "unread") return null
  return (
    <span
      data-slot="count"
      className={cn(
        countVariants({ tone, selected: selected && tone === "neutral" }),
        className
      )}
    >
      {countText(value, { cap, more })}
    </span>
  )
}
