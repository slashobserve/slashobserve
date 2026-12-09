import { InfoIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"

export function AboutTip({
  label,
  children,
}: {
  label: string
  children: string
}) {
  return (
    <Popover>
      <PopoverTrigger
        openOnHover
        delay={150}
        render={<Button size="icon-xs" aria-label={label} />}
      >
        <InfoIcon />
      </PopoverTrigger>
      <PopoverContent
        align="start"
        className="text-[13px] text-muted-foreground"
      >
        {children}
      </PopoverContent>
    </Popover>
  )
}
