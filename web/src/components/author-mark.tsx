import type { AuthorMarkModel, PersonTint } from "@/lib/author"
import { cn } from "@/lib/utils"

const personClasses: Record<PersonTint, string> = {
  1: "bg-person-1 text-person-1-foreground",
  2: "bg-person-2 text-person-2-foreground",
  3: "bg-person-3 text-person-3-foreground",
  4: "bg-person-4 text-person-4-foreground",
  5: "bg-person-5 text-person-5-foreground",
  6: "bg-person-6 text-person-6-foreground",
}

const agentTintClasses: Record<PersonTint, string> = {
  1: "border-person-1-foreground text-person-1-foreground",
  2: "border-person-2-foreground text-person-2-foreground",
  3: "border-person-3-foreground text-person-3-foreground",
  4: "border-person-4-foreground text-person-4-foreground",
  5: "border-person-5-foreground text-person-5-foreground",
  6: "border-person-6-foreground text-person-6-foreground",
}

const sizeClasses = { 20: "size-5", 24: "size-6" } as const

function kindClasses(mark: AuthorMarkModel): string {
  switch (mark.kind) {
    case "observe-agent":
      return "bg-primary text-primary-foreground text-xs font-bold"
    case "outside-agent":
      return cn(
        "border-[1.5px] bg-card text-[9px] font-semibold",
        mark.tint === null
          ? "border-foreground text-foreground"
          : agentTintClasses[mark.tint]
      )
    case "person":
      return cn("text-10 font-semibold", personClasses[mark.tint ?? 1])
  }
}

type AuthorMarkProps = {
  mark: AuthorMarkModel
  size?: 20 | 24
  className?: string
}

export function AuthorMark({ mark, size = 24, className }: AuthorMarkProps) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        "grid flex-none place-items-center rounded-full leading-none",
        sizeClasses[size],
        kindClasses(mark),
        className
      )}
    >
      {mark.text}
    </span>
  )
}

type AuthorStackProps = {
  marks: readonly { key: string; mark: AuthorMarkModel; label: string }[]
  label: string
  max?: number
}

export function AuthorStack({ marks, label, max = 5 }: AuthorStackProps) {
  const shown = marks.slice(0, max)
  const hidden = marks.length - shown.length
  return (
    <span
      role="img"
      aria-label={label}
      title={label}
      className="inline-flex items-center gap-[3px]"
    >
      {shown.map((entry) => (
        <AuthorMark key={entry.key} mark={entry.mark} />
      ))}
      {hidden > 0 ? (
        <span className="text-xs text-muted-foreground">+{hidden}</span>
      ) : null}
    </span>
  )
}
