import type { TriggerBacktest } from "./triggers"
import { Muted } from "./section"
import { usdText } from "./state"

const chartWidth = 600
const chartHeight = 64
const margin = 4

function timesText(count: number): string {
  return `${count} ${count === 1 ? "time" : "times"}`
}

function spanText(result: Pick<TriggerBacktest, "from" | "to">): string {
  const hours = Math.round(
    (Date.parse(result.to) - Date.parse(result.from)) / 3_600_000
  )
  if (!Number.isFinite(hours) || hours <= 0) return "the replayed window"
  if (hours < 48) return `${hours} ${hours === 1 ? "hour" : "hours"}`
  return `${Math.round(hours / 24)} days`
}

function windowText(result: Pick<TriggerBacktest, "from" | "to">): string {
  const span = spanText(result)
  return span === "the replayed window" ? span : `the last ${span}`
}

export function backtestSummary(result: TriggerBacktest): string {
  const wakes = `${result.would_wake} ${result.would_wake === 1 ? "wake" : "wakes"} in ${spanText(result)}`
  if (result.would_wake === 0) return wakes
  return result.estimated_spend_usd === null
    ? `${wakes} · up to ${usdText(result.upper_bound_spend_usd)}`
    : `${wakes} · about ${usdText(result.estimated_spend_usd)}`
}

export function BacktestChart({ result }: { result: TriggerBacktest }) {
  const { series, threshold } = result
  if (series.length < 2) return null
  const values = series.map((point) => point.value)
  const low = Math.min(0, ...values, threshold ?? 0)
  const high = Math.max(...values, threshold ?? 0)
  const span = high - low === 0 ? 1 : high - low
  const y = (value: number) =>
    chartHeight - margin - ((value - low) / span) * (chartHeight - 2 * margin)
  const line = series
    .map(
      (point, index) =>
        `${((index / (series.length - 1)) * chartWidth).toFixed(1)},${y(point.value).toFixed(1)}`
    )
    .join(" ")
  return (
    <svg
      role="img"
      aria-label={`The signal over ${windowText(result)}, with the threshold line`}
      viewBox={`0 0 ${chartWidth} ${chartHeight}`}
      preserveAspectRatio="none"
      className="block h-16 w-full"
    >
      {[0.1, 0.4, 0.7, 1].map((fraction) => (
        <line
          key={fraction}
          x1={0}
          x2={chartWidth}
          y1={margin + fraction * (chartHeight - 2 * margin)}
          y2={margin + fraction * (chartHeight - 2 * margin)}
          strokeWidth={1}
          vectorEffect="non-scaling-stroke"
          className="stroke-chart-grid"
        />
      ))}
      {threshold === null ? null : (
        <line
          x1={0}
          x2={chartWidth}
          y1={y(threshold)}
          y2={y(threshold)}
          strokeWidth={1}
          strokeDasharray="4 3"
          vectorEffect="non-scaling-stroke"
          className="stroke-status-critical"
        />
      )}
      <polyline
        points={line}
        fill="none"
        strokeWidth={1.5}
        strokeLinejoin="round"
        vectorEffect="non-scaling-stroke"
        className="stroke-series-1"
      />
    </svg>
  )
}

function spendText(result: TriggerBacktest): string {
  const bound = `At most ${usdText(result.upper_bound_spend_usd)} if every run used its whole budget.`
  if (result.estimated_spend_usd === null) {
    return `No priced run yet to estimate from. ${bound}`
  }
  return `About ${usdText(result.estimated_spend_usd)} at the cost of its recent runs. ${bound}`
}

export function BacktestNotes({ result }: { result: TriggerBacktest }) {
  return (
    <>
      {result.no_data ? (
        <Muted>
          The datasource held no span metrics for this service, so the rule
          would never have fired.
        </Muted>
      ) : null}
      {result.truncated ? (
        <Muted>
          There were more matching events than a replay counts, so this is a
          lower bound.
        </Muted>
      ) : null}
    </>
  )
}

export function BacktestResult({ result }: { result: TriggerBacktest }) {
  return (
    <div
      role="status"
      className="flex flex-col gap-1.5 rounded-card border p-3 text-13"
    >
      <p className="font-semibold">
        Would have woken the agent {timesText(result.would_wake)} in{" "}
        {windowText(result)}.
      </p>
      <BacktestNotes result={result} />
      {result.matching !== result.would_wake ? (
        <Muted>
          It matched {timesText(result.matching)}; the quiet time held the rest
          back.
        </Muted>
      ) : null}
      <Muted>{spendText(result)}</Muted>
      {result.kind === "rule" ? <BacktestChart result={result} /> : null}
    </div>
  )
}
