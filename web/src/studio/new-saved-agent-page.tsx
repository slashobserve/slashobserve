import { emptyForm } from "./form-state"
import { SavedAgentForm } from "./saved-agent-form"

export function NewSavedAgentPage() {
  return <SavedAgentForm initial={emptyForm} />
}
