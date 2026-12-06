import { useEffect, useState } from "react"

import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"

import { DescribePanel } from "./describe-panel"
import { useDraftHandoff } from "./draft-handoff"
import { emptyForm, formOfDraft, type FormState } from "./form-state"
import type { SavedAgentDraft } from "./queries"
import { SavedAgentForm } from "./saved-agent-form"
import type { CreateTrigger } from "./triggers"
import { useDescribe } from "./use-describe"

type Mode = "describe" | "manual"

const modes: readonly { value: Mode; label: string }[] = [
  { value: "describe", label: "Describe" },
  { value: "manual", label: "Manual" },
]

function ModeToggle({
  mode,
  onChange,
}: {
  mode: Mode
  onChange: (next: Mode) => void
}) {
  return (
    <div role="group" aria-label="How to make the agent" className="flex gap-1">
      {modes.map((item) => (
        <Button
          key={item.value}
          type="button"
          size="sm"
          variant={mode === item.value ? "secondary" : "outline"}
          aria-pressed={mode === item.value}
          onClick={() => onChange(item.value)}
        >
          {item.label}
        </Button>
      ))}
    </div>
  )
}

type Carried = {
  form: FormState
  triggers: readonly CreateTrigger[]
  count: number
}

function carriedOf(draft: SavedAgentDraft | null, count: number): Carried {
  return draft === null
    ? { form: emptyForm, triggers: [], count }
    : { form: formOfDraft(draft), triggers: draft.triggers, count }
}

export function NewSavedAgentPage() {
  const session = useDescribe()
  const [offered] = useState(() => useDraftHandoff.getState().draft)
  const [mode, setMode] = useState<Mode>(
    offered === null ? "describe" : "manual"
  )
  const [carried, setCarried] = useState<Carried>(() => carriedOf(offered, 0))

  useEffect(() => {
    useDraftHandoff.getState().clear()
  }, [])

  function editInManual(draft: SavedAgentDraft) {
    setCarried((current) => carriedOf(draft, current.count + 1))
    setMode("manual")
  }

  const toggle = <ModeToggle mode={mode} onChange={setMode} />
  return (
    <>
      <div hidden={mode !== "describe"}>
        <PageHeader
          title="New agent"
          description="Say what the agent should watch, when it should wake and where it should report. You get a draft and a backtest to check before anything runs."
        />
        <div className="mb-4">{toggle}</div>
        <DescribePanel session={session} examples onEdit={editInManual} />
      </div>
      <div hidden={mode !== "manual"}>
        <SavedAgentForm
          key={carried.count}
          initial={carried.form}
          triggers={carried.triggers}
          toggle={<div className="mb-4">{toggle}</div>}
        />
      </div>
    </>
  )
}
