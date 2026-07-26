import * as React from 'react'
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import type { LabelCount, StatsPoint } from '@/lib/api'
import { formatClock, formatMs, formatNumber } from '@/lib/utils'

/**
 * Chart ink and series colors come from CSS custom properties so light/dark
 * swap in one place. Recharts needs concrete values, so they are read off the
 * document and refreshed whenever the theme changes.
 */
function useChartTokens(theme: string) {
  return React.useMemo(() => {
    const style = getComputedStyle(document.documentElement)
    const read = (name: string, fallback: string) => style.getPropertyValue(name).trim() || fallback
    return {
      safe: read('--safe', '#047a40'),
      caution: read('--caution', '#b28827'),
      unsafe: read('--unsafe', '#bd4049'),
      failopen: read('--failopen', '#7c3aed'),
      grid: read('--border', '#e4e4e7'),
      ink: read('--muted-foreground', '#71717a'),
      surface: read('--card', '#ffffff'),
      // eslint-disable-next-line react-hooks/exhaustive-deps
    }
  }, [theme])
}

const AXIS_TICK = { fontSize: 11, fill: 'var(--muted-foreground)' }

interface TooltipRow {
  label: string
  value: number
  color?: string
}

function ChartTooltip({
  title,
  rows,
  footer,
}: {
  title: string
  rows: TooltipRow[]
  footer?: string
}) {
  return (
    <div className="bg-popover text-popover-foreground rounded-lg border px-3 py-2 text-xs shadow-md">
      <div className="mb-1.5 font-medium">{title}</div>
      <div className="grid gap-1">
        {rows.map((r) => (
          <div key={r.label} className="flex items-center justify-between gap-4">
            <span className="text-muted-foreground flex items-center gap-1.5">
              {r.color && (
                <span
                  className="size-2 rounded-[2px]"
                  style={{ backgroundColor: r.color }}
                  aria-hidden
                />
              )}
              {r.label}
            </span>
            <span className="tabular font-medium">{formatNumber(r.value)}</span>
          </div>
        ))}
      </div>
      {footer && <div className="text-muted-foreground mt-1.5 border-t pt-1.5">{footer}</div>}
    </div>
  )
}

/** Legend is always present for >= 2 series, so identity is never color-alone. */
export function ChartLegend({ items }: { items: { label: string; color: string }[] }) {
  return (
    <div className="text-muted-foreground flex flex-wrap items-center gap-x-4 gap-y-1 text-xs">
      {items.map((it) => (
        <span key={it.label} className="flex items-center gap-1.5">
          <span
            className="size-2.5 rounded-[3px]"
            style={{ backgroundColor: it.color }}
            aria-hidden
          />
          {it.label}
        </span>
      ))}
    </div>
  )
}

/** Stacked verdict volume over time. Three ordered states: safe -> caution -> unsafe. */
export function VerdictAreaChart({ data, theme }: { data: StatsPoint[]; theme: string }) {
  const c = useChartTokens(theme)
  const series = [
    { key: 'safe', label: '安全', color: c.safe },
    { key: 'controversial', label: '需注意', color: c.caution },
    { key: 'unsafe', label: '不安全', color: c.unsafe },
  ] as const

  return (
    <div className="grid gap-3">
      <ChartLegend items={series.map((s) => ({ label: s.label, color: s.color }))} />
      <ResponsiveContainer width="100%" height={240}>
        <AreaChart data={data} margin={{ top: 4, right: 8, bottom: 0, left: -16 }}>
          <defs>
            {series.map((s) => (
              <linearGradient key={s.key} id={`fill-${s.key}`} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" stopColor={s.color} stopOpacity={0.55} />
                <stop offset="100%" stopColor={s.color} stopOpacity={0.08} />
              </linearGradient>
            ))}
          </defs>
          <CartesianGrid stroke={c.grid} strokeDasharray="3 3" vertical={false} />
          <XAxis
            dataKey="ts"
            tickFormatter={formatClock}
            tick={AXIS_TICK}
            tickLine={false}
            axisLine={false}
            minTickGap={44}
          />
          <YAxis tick={AXIS_TICK} tickLine={false} axisLine={false} width={44} allowDecimals={false} />
          <Tooltip
            cursor={{ stroke: c.ink, strokeWidth: 1, strokeDasharray: '3 3' }}
            content={({ active, payload, label }) => {
              if (!active || !payload?.length) return null
              const total = payload.reduce((sum, p) => sum + (Number(p.value) || 0), 0)
              return (
                <ChartTooltip
                  title={formatClock(String(label))}
                  rows={payload.map((p) => ({
                    label: series.find((s) => s.key === p.dataKey)?.label ?? String(p.dataKey),
                    value: Number(p.value) || 0,
                    color: p.color,
                  }))}
                  footer={`合计 ${formatNumber(total)}`}
                />
              )
            }}
          />
          {series.map((s) => (
            <Area
              key={s.key}
              type="monotone"
              dataKey={s.key}
              stackId="verdict"
              stroke={s.color}
              strokeWidth={2}
              fill={`url(#fill-${s.key})`}
              // 2px surface gap keeps adjacent stack segments readable
              style={{ filter: `drop-shadow(0 -1px 0 ${c.surface})` }}
              isAnimationActive={false}
            />
          ))}
        </AreaChart>
      </ResponsiveContainer>
    </div>
  )
}

/** Single-series latency trend — one series, so no legend box; the title names it. */
export function LatencyChart({ data, theme }: { data: StatsPoint[]; theme: string }) {
  const c = useChartTokens(theme)
  return (
    <ResponsiveContainer width="100%" height={180}>
      <LineChart data={data} margin={{ top: 4, right: 8, bottom: 0, left: -16 }}>
        <CartesianGrid stroke={c.grid} strokeDasharray="3 3" vertical={false} />
        <XAxis
          dataKey="ts"
          tickFormatter={formatClock}
          tick={AXIS_TICK}
          tickLine={false}
          axisLine={false}
          minTickGap={44}
        />
        <YAxis
          tick={AXIS_TICK}
          tickLine={false}
          axisLine={false}
          width={44}
          tickFormatter={(v) => `${Math.round(Number(v))}`}
        />
        <Tooltip
          cursor={{ stroke: c.ink, strokeWidth: 1, strokeDasharray: '3 3' }}
          content={({ active, payload, label }) => {
            if (!active || !payload?.length) return null
            const p = payload[0]
            const point = p.payload as StatsPoint
            return (
              <ChartTooltip
                title={formatClock(String(label))}
                rows={[{ label: '平均延迟', value: Math.round(Number(p.value) || 0), color: p.color }]}
                footer={`峰值 ${formatMs(point.max_latency_ms)} · 请求 ${formatNumber(point.total)}`}
              />
            )
          }}
        />
        <Line
          type="monotone"
          dataKey="avg_latency_ms"
          stroke={c.safe}
          strokeWidth={2}
          dot={false}
          activeDot={{ r: 4, strokeWidth: 2, stroke: c.surface }}
          isAnimationActive={false}
        />
      </LineChart>
    </ResponsiveContainer>
  )
}

/**
 * Category magnitude ranking. Nominal categories ordered by value, so every bar
 * takes the same hue — bar length already encodes the value.
 */
export function CategoryBarChart({ data, theme }: { data: LabelCount[]; theme: string }) {
  const c = useChartTokens(theme)
  if (!data.length) {
    return (
      <div className="text-muted-foreground flex h-[200px] items-center justify-center text-sm">
        窗口内没有命中任何分类
      </div>
    )
  }
  return (
    <ResponsiveContainer width="100%" height={Math.max(160, data.length * 32)}>
      <BarChart data={data} layout="vertical" margin={{ top: 0, right: 40, bottom: 0, left: 8 }}>
        <CartesianGrid stroke={c.grid} strokeDasharray="3 3" horizontal={false} />
        <XAxis type="number" tick={AXIS_TICK} tickLine={false} axisLine={false} allowDecimals={false} />
        <YAxis
          type="category"
          dataKey="label"
          tick={AXIS_TICK}
          tickLine={false}
          axisLine={false}
          width={140}
        />
        <Tooltip
          cursor={{ fill: c.grid, fillOpacity: 0.35 }}
          content={({ active, payload }) => {
            if (!active || !payload?.length) return null
            const row = payload[0].payload as LabelCount
            return <ChartTooltip title={row.label} rows={[{ label: '命中次数', value: row.count }]} />
          }}
        />
        <Bar dataKey="count" radius={[0, 4, 4, 0]} isAnimationActive={false} barSize={16}>
          {data.map((d) => (
            <Cell key={d.label} fill={c.unsafe} />
          ))}
        </Bar>
      </BarChart>
    </ResponsiveContainer>
  )
}
