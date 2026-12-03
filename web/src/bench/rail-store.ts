import { create } from "zustand"

type Picked = { runId: string; evidenceId: string | null }

export const railTabs = ["evidence", "ledger", "pinned"] as const

type RailTab = (typeof railTabs)[number]

type RailState = {
  closed: boolean
  picked: Picked | null
  holds: number
  tab: RailTab
  setClosed: (closed: boolean) => void
  pick: (runId: string, evidenceId: string | null) => void
  setTab: (tab: RailTab) => void
  hold: () => void
  release: () => void
}

export const useRailStore = create<RailState>((set) => ({
  closed: false,
  picked: null,
  holds: 0,
  tab: "evidence",
  setClosed: (closed) => set({ closed }),
  pick: (runId, evidenceId) =>
    set(
      evidenceId === null
        ? { picked: { runId, evidenceId } }
        : { picked: { runId, evidenceId }, tab: "evidence" }
    ),
  setTab: (tab) => set({ tab }),
  hold: () => set((state) => ({ holds: state.holds + 1 })),
  release: () => set((state) => ({ holds: Math.max(0, state.holds - 1) })),
}))
