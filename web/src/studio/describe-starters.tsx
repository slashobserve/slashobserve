import { CalendarIcon, GaugeIcon, ZapIcon, type LucideIcon } from "lucide-react"

type Starter = { icon: LucideIcon; text: string }

const starters: readonly Starter[] = [
  {
    icon: GaugeIcon,
    text: "Watch checkout errors and find what they follow",
  },
  { icon: CalendarIcon, text: "Check cart health every night at 02:00" },
  {
    icon: ZapIcon,
    text: "Look at every deploy to payment and tell me if it broke something",
  },
]

export function DescribeStarters({
  onPick,
}: {
  onPick: (text: string) => void
}) {
  return (
    <section aria-labelledby="describe-starters" className="flex flex-col">
      <h3 id="describe-starters" className="pb-1 text-13 font-medium">
        Try one
      </h3>
      <ul className="flex flex-col">
        {starters.map((starter) => (
          <li key={starter.text} className="border-b last:border-b-0">
            <button
              type="button"
              className="flex h-11 w-full items-center gap-3 text-left text-13 hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
              onClick={() => onPick(starter.text)}
            >
              <starter.icon
                aria-hidden="true"
                className="size-4 flex-none text-muted-foreground"
              />
              {starter.text}
            </button>
          </li>
        ))}
      </ul>
    </section>
  )
}
