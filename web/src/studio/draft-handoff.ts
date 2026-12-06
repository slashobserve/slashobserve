import { create } from "zustand"

import type { SavedAgentDraft } from "./queries"

type Handoff = {
  draft: SavedAgentDraft | null
  offer: (draft: SavedAgentDraft) => void
  clear: () => void
}

export const useDraftHandoff = create<Handoff>((set) => ({
  draft: null,
  offer: (draft) => set({ draft }),
  clear: () => set({ draft: null }),
}))
