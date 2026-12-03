import { create } from "zustand"

type Picked = { runId: string; evidenceId: string | null }

type RailState = {
  closed: boolean
  picked: Picked | null
  holds: number
  setClosed: (closed: boolean) => void
  pick: (runId: string, evidenceId: string | null) => void
  hold: () => void
  release: () => void
}

export const useRailStore = create<RailState>((set) => ({
  closed: false,
  picked: null,
  holds: 0,
  setClosed: (closed) => set({ closed }),
  pick: (runId, evidenceId) => set({ picked: { runId, evidenceId } }),
  hold: () => set((state) => ({ holds: state.holds + 1 })),
  release: () => set((state) => ({ holds: Math.max(0, state.holds - 1) })),
}))
