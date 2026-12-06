import type { TriggerBacktest } from "./triggers"
import { Muted } from "./section"
import { usdText } from "./state"

const chartWidth = 600
const chartHeight = 80
const margin = 4

function timesText(count: number): string {
  return `${count} ${count === 1 ? "time" : "times"}`
}

function BacktestChart({
  series,
  threshold,
}: {
  series: TriggerBacktest["series"]
  threshold: number | null
}) {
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
      aria-label="The signal over the last 7 days, with the threshold line"
      viewBox={`0 0 ${chartWidth} ${chartHeight}`}
      preserveAspectRatio="none"
      className="block h-20 w-full rounded-control border"
    >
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
        className="stroke-foreground"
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

export function BacktestResult({ result }: { result: TriggerBacktest }) {
  return (
    <div
      role="status"
      className="flex flex-col gap-1.5 rounded-card border p-3 text-[13px]"
    >
      <p className="font-semibold">
        Would have woken the agent {timesText(result.would_wake)} in the last 7
        days.
      </p>
      {result.no_data ? (
        <Muted>
          The datasource held no span metrics for this service, so the rule
          would never have fired.
        </Muted>
      ) : null}
      {result.matching !== result.would_wake ? (
        <Muted>
          It matched {timesText(result.matching)}; the quiet time held the rest
          back.
        </Muted>
      ) : null}
      {result.truncated ? (
        <Muted>
          There were more matching events than a replay counts, so this is a
          lower bound.
        </Muted>
      ) : null}
      <Muted>{spendText(result)}</Muted>
      {result.kind === "rule" ? (
        <BacktestChart series={result.series} threshold={result.threshold} />
      ) : null}
    </div>
  )
}
