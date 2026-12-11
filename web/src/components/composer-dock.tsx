import type { ReactNode } from "react"

export function ComposerDock({ children }: { children: ReactNode }) {
  return (
    <div className="sticky -bottom-7 w-full max-w-[820px] bg-background pt-2 pb-2.5 narrow:-mx-4 narrow:w-[calc(100%+2rem)] narrow:max-w-none narrow:border-t narrow:px-4">
      {children}
    </div>
  )
}
