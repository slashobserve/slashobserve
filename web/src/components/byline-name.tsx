import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import { cn } from "@/lib/utils"

type BylineNameProps = {
  name: string
  acting: string | null
  className?: string | undefined
}

export function BylineName({ name, acting, className }: BylineNameProps) {
  if (acting === null) return <span className={className}>{name}</span>
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <span
            tabIndex={0}
            className={cn(
              "rounded-sm outline-none focus-visible:ring-2 focus-visible:ring-ring",
              className
            )}
          />
        }
      >
        <span>{name}</span>
        <span className="sr-only">, {acting}</span>
      </TooltipTrigger>
      <TooltipContent
        side="top"
        className="rounded-full px-2 py-0.5 text-11 whitespace-nowrap"
      >
        {acting}
      </TooltipContent>
    </Tooltip>
  )
}
