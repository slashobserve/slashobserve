import { cva, type VariantProps } from "class-variance-authority"

import { cn } from "@/lib/utils"

const badgeVariants = cva(
  "inline-flex h-6 w-fit shrink-0 items-center justify-center gap-1 overflow-hidden rounded-chip border border-transparent px-1.5 text-xs leading-4 font-medium whitespace-nowrap [&>svg]:pointer-events-none [&>svg]:size-3",
  {
    variants: {
      variant: {
        muted: "bg-muted text-muted-foreground",
        accent: "bg-primary-container text-on-primary-container",
        ok: "bg-status-ok-container text-status-ok",
        warning: "bg-status-warning-container text-status-warning",
        critical: "bg-status-critical-container text-status-critical",
        outline: "border-border text-foreground",
      },
    },
    defaultVariants: { variant: "muted" },
  }
)

function Badge({
  className,
  variant,
  ...props
}: React.ComponentProps<"span"> & VariantProps<typeof badgeVariants>) {
  return (
    <span className={cn(badgeVariants({ variant }), className)} {...props} />
  )
}

type BadgeVariant = VariantProps<typeof badgeVariants>["variant"]

export { Badge, type BadgeVariant }
