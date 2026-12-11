import { useEffect, useRef, useState } from "react"
import { useQueryClient } from "@tanstack/react-query"

import { savedAgentKeys } from "@/api/keys"

import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"

import { DescribePanel } from "./describe-panel"
import {
  emptyForm,
  extrasOfDraft,
  formOfDraft,
  noExtras,
  type DraftExtras,
  type FormState,
} from "./form-state"
import type { SavedAgentDraft } from "./queries"
import { SavedAgentForm } from "./saved-agent-form"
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
  extras: DraftExtras
  count: number
}

function carriedOf(draft: SavedAgentDraft | null, count: number): Carried {
  return draft === null
    ? { form: emptyForm, extras: noExtras, count }
    : { form: formOfDraft(draft), extras: extrasOfDraft(draft), count }
}

type Handed = { text: string; failed: boolean }

export function NewSavedAgentPage() {
  const session = useDescribe()
  const queryClient = useQueryClient()
  const [mode, setMode] = useState<Mode>("describe")
  const [carried, setCarried] = useState<Carried>(() => carriedOf(null, 0))
  const [handed, setHanded] = useState<Handed | null>(() => {
    const text = queryClient.getQueryData<string>(savedAgentKeys.requestHandoff)
    return text === undefined ? null : { text, failed: false }
  })
  const asked = useRef(false)

  useEffect(() => {
    if (handed === null || asked.current) return
    asked.current = true
    queryClient.removeQueries({ queryKey: savedAgentKeys.requestHandoff })
    const { text } = handed
    void session
      .ask(text)
      .then((drafted) => setHanded(drafted ? null : { text, failed: true }))
  }, [handed, queryClient, session])

  function editInManual(draft: SavedAgentDraft) {
    setCarried((current) => carriedOf(draft, current.count + 1))
    setMode("manual")
  }

  const toggle = <ModeToggle mode={mode} onChange={setMode} />
  return (
    <>
      <PageHeader
        title="New agent"
        about="You get a draft and a backtest to check. Nothing runs until you press Run now."
      />
      <div hidden={mode !== "describe"}>
        <div className="mb-4">{toggle}</div>
        <DescribePanel
          session={session}
          examples
          asking={handed === null || handed.failed ? null : handed.text}
          restoredText={handed?.failed === true ? handed.text : ""}
          onEdit={editInManual}
        />
      </div>
      <div hidden={mode !== "manual"}>
        <SavedAgentForm
          key={carried.count}
          initial={carried.form}
          extras={carried.extras}
          toggle={<div className="mb-4">{toggle}</div>}
        />
      </div>
    </>
  )
}
