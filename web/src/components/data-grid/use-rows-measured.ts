import { useEffect, useState, type RefObject } from "react"

import { rowsMeasured } from "./grid-dom"

export const measuredPollMs = 50
export const measuredGiveUpMs = 5000

export function useRowsMeasured(
  ref: RefObject<HTMLElement | null>,
  active: boolean
): boolean {
  const [measured, setMeasured] = useState(false)

  useEffect(() => {
    const element = ref.current
    if (!active || element === null) return
    const started = Date.now()
    const timer = setInterval(() => {
      if (!rowsMeasured(element) && Date.now() - started < measuredGiveUpMs) {
        return
      }
      clearInterval(timer)
      setMeasured(true)
    }, measuredPollMs)
    return () => {
      clearInterval(timer)
      setMeasured(false)
    }
  }, [ref, active])

  return !active || measured
}
