import { useQuery } from "@tanstack/react-query"

import { foldersQuery } from "@/folders/queries"

import type { SavedAgentDraft } from "./queries"
import { triggerSentence } from "./trigger-text"
import { savedAgentTriggersQuery } from "./triggers"

type Change = NonNullable<SavedAgentDraft["change"]>

const fieldText: Record<
  Exclude<Change["fields"][number], "triggers">,
  string
> = {
  name: "name",
  instructions: "brief",
  datasources: "datasources",
  folders: "folders",
  tools: "tools",
  budget: "budget",
}

function Item({ mark, children }: { mark: string; children: string }) {
  return (
    <li className="flex items-baseline gap-2 text-13">
      <span
        aria-hidden="true"
        className="w-3 flex-none text-center font-mono text-muted-foreground"
      >
        {mark}
      </span>
      <span className="min-w-0 wrap-anywhere">{children}</span>
    </li>
  )
}

export function ChangeSummary({ change }: { change: Change }) {
  const triggers = useQuery(savedAgentTriggersQuery(change.agent_id)).data
  const folders = useQuery(foldersQuery()).data
  const folderTitle = (id: string) =>
    folders?.find((f) => f.id === id)?.title ?? id
  const fields = change.fields.flatMap((field) =>
    field === "triggers" ? [] : [fieldText[field]]
  )
  const removed = change.remove_triggers.map((id) => {
    const trigger = triggers?.find((t) => t.id === id)
    return {
      id,
      text:
        trigger === undefined
          ? "a trigger it had"
          : triggerSentence(trigger, folderTitle),
    }
  })

  return (
    <section aria-labelledby="draft-changes" className="flex flex-col gap-1.5">
      <h3 id="draft-changes" className="text-13 font-semibold">
        What changes
      </h3>
      <ul className="flex flex-col gap-1">
        {fields.map((field) => (
          <Item key={field} mark="~">{`Changes the ${field}`}</Item>
        ))}
        {change.add_triggers.map((trigger, index) => (
          <Item key={`add:${index}:${JSON.stringify(trigger)}`} mark="+">
            {`Wakes on ${triggerSentence(trigger, folderTitle)}`}
          </Item>
        ))}
        {removed.map((trigger) => (
          <Item key={`remove:${trigger.id}`} mark="-">
            {`No longer wakes on ${trigger.text}`}
          </Item>
        ))}
      </ul>
    </section>
  )
}
