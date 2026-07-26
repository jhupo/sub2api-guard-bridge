import * as React from 'react'
import { useQuery } from '@tanstack/react-query'
import { Activity, AlertTriangle, Gauge, ShieldAlert, ShieldCheck, Timer, Zap } from 'lucide-react'
import { api } from '@/lib/api'
import { useTheme } from '@/lib/theme'
import { formatMs, formatNumber, formatPercent } from '@/lib/utils'
import { StatCard } from '@/components/stat-card'
import { CategoryBarChart, LatencyChart, VerdictAreaChart } from '@/components/charts'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'

const WINDOWS = [
  { value: '60', label: '最近 1 小时' },
  { value: '360', label: '最近 6 小时' },
  { value: '1440', label: '最近 24 小时' },
]

export function DashboardPage() {
  const [minutes, setMinutes] = React.useState('60')
  const { resolved } = useTheme()

  const metrics = useQuery({
    queryKey: ['metrics'],
    queryFn: api.metrics,
    refetchInterval: 5000,
  })
  const stats = useQuery({
    queryKey: ['stats', minutes],
    queryFn: () => api.stats(Number(minutes)),
    refetchInterval: 15000,
  })

  const m = metrics.data
  const s = stats.data
  const successRate = m && m.total > 0 ? m.success / m.total : undefined

  return (
    <div className="grid gap-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard
          label="当前并发"
          value={m ? `${formatNumber(m.inflight)} / ${formatNumber(m.max_inflight)}` : '—'}
          hint="达到上限即返回 503"
          icon={<Gauge />}
          loading={metrics.isPending}
        />
        <StatCard
          label="QPS（60 秒窗口）"
          value={m ? m.qps.toFixed(2) : '—'}
          hint={m ? `累计 ${formatNumber(m.total)} 次请求` : undefined}
          icon={<Activity />}
          loading={metrics.isPending}
        />
        <StatCard
          label="P95 延迟"
          value={m ? formatMs(m.p95_latency_ms) : '—'}
          hint={m ? `平均 ${formatMs(m.avg_latency_ms)}` : undefined}
          icon={<Timer />}
          loading={metrics.isPending}
        />
        <StatCard
          label="成功率"
          value={formatPercent(successRate)}
          hint={m ? `错误 ${formatNumber(m.errors)} · 限流 ${formatNumber(m.limited)}` : undefined}
          icon={<ShieldCheck />}
          tone={successRate !== undefined && successRate < 0.95 ? 'unsafe' : 'default'}
          loading={metrics.isPending}
        />
      </div>

      {/* fail-open means moderation was skipped — it gets its own alert row */}
      {m && m.fail_open > 0 && (
        <Card className="border-failopen/40 bg-failopen/5 py-3">
          <CardContent className="flex items-start gap-3">
            <AlertTriangle className="text-failopen mt-0.5 size-4 shrink-0" />
            <div className="text-sm">
              <span className="text-failopen font-medium">
                {formatNumber(m.fail_open)} 次请求以 fail-open 放行
              </span>
              <span className="text-muted-foreground">
                　上游不可用时按 FAIL_MODE=safe 直接放行，这些请求未经过实际审核。
              </span>
            </div>
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <CardTitle>审核结果趋势</CardTitle>
              <CardDescription>按分钟聚合的判定分布，独立于审计记录模式。</CardDescription>
            </div>
            <Select value={minutes} onValueChange={setMinutes}>
              <SelectTrigger size="sm" className="w-[150px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {WINDOWS.map((w) => (
                  <SelectItem key={w.value} value={w.value}>
                    {w.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </CardHeader>
        <CardContent>
          {stats.isPending || !s ? (
            <Skeleton className="h-[264px] w-full" />
          ) : (
            <VerdictAreaChart data={s.series} theme={resolved} />
          )}
        </CardContent>
      </Card>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>命中分类 Top 10</CardTitle>
            <CardDescription>窗口内被判定违规的安全分类。</CardDescription>
          </CardHeader>
          <CardContent>
            {stats.isPending || !s ? (
              <Skeleton className="h-[200px] w-full" />
            ) : (
              <CategoryBarChart data={s.top_categories} theme={resolved} />
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>平均延迟</CardTitle>
            <CardDescription>上游审核调用的每分钟平均耗时（毫秒）。</CardDescription>
          </CardHeader>
          <CardContent>
            {stats.isPending || !s ? (
              <Skeleton className="h-[180px] w-full" />
            ) : (
              <LatencyChart data={s.series} theme={resolved} />
            )}
          </CardContent>
        </Card>
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>窗口汇总</CardTitle>
            <CardDescription>
              {s ? `${WINDOWS.find((w) => w.value === minutes)?.label}共 ${formatNumber(s.total)} 次请求` : '—'}
            </CardDescription>
          </CardHeader>
          <CardContent className="px-0">
            {/* The table view is also the relief channel for the chart colors:
                every series value is readable without relying on hue. */}
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>判定</TableHead>
                  <TableHead className="text-right">次数</TableHead>
                  <TableHead className="text-right">占比</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {s &&
                  (
                    [
                      ['安全', s.safe, 'bg-safe'],
                      ['需注意', s.controversial, 'bg-caution'],
                      ['不安全', s.unsafe, 'bg-unsafe'],
                      ['fail-open 放行', s.fail_open, 'bg-failopen'],
                      ['上游错误', s.errors, 'bg-muted-foreground'],
                      ['限流拒绝', s.limited, 'bg-muted-foreground'],
                    ] as const
                  ).map(([label, count, dot]) => (
                    <TableRow key={label}>
                      <TableCell className="flex items-center gap-2">
                        <span className={`size-2.5 rounded-[3px] ${dot}`} aria-hidden />
                        {label}
                      </TableCell>
                      <TableCell className="tabular text-right">{formatNumber(count)}</TableCell>
                      <TableCell className="text-muted-foreground tabular text-right">
                        {formatPercent(s.total > 0 ? count / s.total : 0)}
                      </TableCell>
                    </TableRow>
                  ))}
              </TableBody>
            </Table>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>模型与 Profile</CardTitle>
            <CardDescription>窗口内被调用的上游模型和解析 Profile。</CardDescription>
          </CardHeader>
          <CardContent className="grid gap-4">
            <div>
              <div className="text-muted-foreground mb-2 flex items-center gap-1.5 text-xs font-medium">
                <Zap className="size-3.5" /> 模型
              </div>
              <div className="grid gap-1.5">
                {s?.top_models.length ? (
                  s.top_models.map((it) => (
                    <div key={it.label} className="flex items-center justify-between gap-3 text-sm">
                      <span className="truncate font-mono text-xs">{it.label}</span>
                      <span className="tabular text-muted-foreground">{formatNumber(it.count)}</span>
                    </div>
                  ))
                ) : (
                  <span className="text-muted-foreground text-sm">暂无数据</span>
                )}
              </div>
            </div>
            <div>
              <div className="text-muted-foreground mb-2 flex items-center gap-1.5 text-xs font-medium">
                <ShieldAlert className="size-3.5" /> Profile
              </div>
              <div className="grid gap-1.5">
                {s?.by_profile.length ? (
                  s.by_profile.map((it) => (
                    <div key={it.label} className="flex items-center justify-between gap-3 text-sm">
                      <span className="truncate font-mono text-xs">{it.label}</span>
                      <span className="tabular text-muted-foreground">{formatNumber(it.count)}</span>
                    </div>
                  ))
                ) : (
                  <span className="text-muted-foreground text-sm">暂无数据</span>
                )}
              </div>
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  )
}
