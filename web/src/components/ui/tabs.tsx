import { createContext, useContext } from "react"
import { Tabs as TabsPrimitive } from "@base-ui/react/tabs"

import { cn } from "@/lib/utils"

import { segmentedItem, segmentedTrack } from "./segmented"

const withCount = "gap-1.5 [&>[data-slot=count]]:ml-0"

const variants = {
  segmented: { list: segmentedTrack, tab: cn(segmentedItem, withCount) },
  line: {
    list: "flex w-fit items-center gap-[18px]",
    tab: cn(
      withCount,
      "relative -mb-px inline-flex items-center justify-center border-b-2 border-transparent px-0 pb-2 text-[13px] font-medium whitespace-nowrap text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-disabled:pointer-events-none data-disabled:opacity-50 data-active:border-foreground data-active:text-foreground"
    ),
  },
  filled: {
    list: "flex w-fit items-center gap-1",
    tab: cn(
      withCount,
      "relative inline-flex h-7 items-center justify-center rounded-control px-3 text-[13px] font-medium whitespace-nowrap text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-disabled:pointer-events-none data-disabled:opacity-50 data-active:bg-muted data-active:text-foreground"
    ),
  },
}

type Variant = keyof typeof variants

const VariantContext = createContext<Variant>("segmented")

function Tabs({ className, ...props }: TabsPrimitive.Root.Props) {
  return (
    <TabsPrimitive.Root
      className={cn("flex flex-col gap-2", className)}
      {...props}
    />
  )
}

function TabsList({
  className,
  variant = "segmented",
  ...props
}: TabsPrimitive.List.Props & { variant?: Variant }) {
  return (
    <VariantContext.Provider value={variant}>
      <TabsPrimitive.List
        className={cn(variants[variant].list, className)}
        {...props}
      />
    </VariantContext.Provider>
  )
}

function TabsTrigger({ className, ...props }: TabsPrimitive.Tab.Props) {
  const variant = useContext(VariantContext)
  return (
    <TabsPrimitive.Tab
      className={cn(variants[variant].tab, className)}
      {...props}
    />
  )
}

function TabsContent({ className, ...props }: TabsPrimitive.Panel.Props) {
  return (
    <TabsPrimitive.Panel
      className={cn("flex-1 text-sm outline-none", className)}
      {...props}
    />
  )
}

export { Tabs, TabsList, TabsTrigger, TabsContent }
