import * as React from 'react'
import { useQuery } from '@tanstack/react-query'
import { RefreshCw, Search } from 'lucide-react'
import { api, type EventFilters, type GuardEvent } from '@/lib/api'
import { formatDateTime, formatNumber, formatRelativeTime } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'

const ANY = '__any__'

function safetyBadge(ev: GuardEvent) {
  if (!ev.ok) return <Badge variant="destructive">失败</Badge>
  switch (ev.safety) {
    case 'safe':
      return <Badge variant="safe">安全</Badge>
    case 'controversial':
      return <Badge variant="caution">需注意</Badge>
    case 'unsafe':
      return <Badge variant="unsafe">不安全</Badge>
    case 'fail_open':
      return <Badge variant="failopen">fail-open</Badge>
    default:
      return <Badge variant="outline">{ev.safety || '—'}</Badge>
  }
}

export function LogsPage() {
  const [filters, setFilters] = React.useState<EventFilters>({ limit: 100 })
  const [modelInput, setModelInput] = React.useState('')
  const [autoRefresh, setAutoRefresh] = React.useState(true)
  const [selected, setSelected] = React.useState<GuardEvent | null>(null)

  const events = useQuery({
    queryKey: ['events', filters],
    queryFn: () => api.events(filters),
    // pause polling while a detail sheet is open so the row can't vanish
    refetchInterval: autoRefresh && !selected ? 5000 : false,
  })

  const patch = (next: Partial<EventFilters>) => setFilters((prev) => ({ ...prev, ...next }))
  const pick = (key: keyof EventFilters) => (v: string) =>
    patch({ [key]: v === ANY ? undefined : v } as Partial<EventFilters>)

  return (
    <>
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <CardTitle>审计日志</CardTitle>
              <CardDescription>
                内存环形缓冲 + JSONL 落盘的最近事件，点击行查看详情。
              </CardDescription>
            </div>
            <div className="flex items-center gap-3">
              <Label className="text-muted-foreground text-xs font-normal">
                <Switch checked={autoRefresh} onCheckedChange={setAutoRefresh} />
                自动刷新
              </Label>
              <Button
                variant="outline"
                size="sm"
                onClick={() => events.refetch()}
                disabled={events.isFetching}
              >
                <RefreshCw className={events.isFetching ? 'animate-spin' : undefined} />
                刷新
              </Button>
            </div>
          </div>
        </CardHeader>

        <CardContent className="grid gap-3">
          <div className="flex flex-wrap gap-2">
            <Select value={filters.path ?? ANY} onValueChange={pick('path')}>
              <SelectTrigger size="sm" className="w-[190px]">
                <SelectValue placeholder="全部路径" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={ANY}>全部路径</SelectItem>
                <SelectItem value="/v1/chat/completions">/v1/chat/completions</SelectItem>
                <SelectItem value="/v1/moderations">/v1/moderations</SelectItem>
              </SelectContent>
            </Select>

            <Select value={filters.safety ?? ANY} onValueChange={pick('safety')}>
              <SelectTrigger size="sm" className="w-[140px]">
                <SelectValue placeholder="全部判定" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={ANY}>全部判定</SelectItem>
                <SelectItem value="safe">安全</SelectItem>
                <SelectItem value="controversial">需注意</SelectItem>
                <SelectItem value="unsafe">不安全</SelectItem>
                <SelectItem value="fail_open">fail-open</SelectItem>
                <SelectItem value="error">错误</SelectItem>
              </SelectContent>
            </Select>

            <Select value={filters.flagged ?? ANY} onValueChange={pick('flagged')}>
              <SelectTrigger size="sm" className="w-[130px]">
                <SelectValue placeholder="是否命中" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={ANY}>是否命中</SelectItem>
                <SelectItem value="true">仅命中</SelectItem>
                <SelectItem value="false">仅未命中</SelectItem>
              </SelectContent>
            </Select>

            <Select value={filters.ok ?? ANY} onValueChange={pick('ok')}>
              <SelectTrigger size="sm" className="w-[130px]">
                <SelectValue placeholder="全部状态" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={ANY}>全部状态</SelectItem>
                <SelectItem value="true">成功</SelectItem>
                <SelectItem value="false">失败</SelectItem>
              </SelectContent>
            </Select>

            <form
              className="relative"
              onSubmit={(e) => {
                e.preventDefault()
                patch({ model: modelInput.trim() || undefined })
              }}
            >
              <Search className="text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2" />
              <Input
                className="h-8 w-[200px] pl-8 text-sm"
                placeholder="按模型精确过滤"
                value={modelInput}
                onChange={(e) => setModelInput(e.target.value)}
              />
            </form>

            <Select value={String(filters.limit ?? 100)} onValueChange={(v) => patch({ limit: Number(v) })}>
              <SelectTrigger size="sm" className="w-[110px]">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {[50, 100, 200, 500].map((n) => (
                  <SelectItem key={n} value={String(n)}>
                    {n} 条
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </CardContent>

        <div className="border-t">
          {events.isPending ? (
            <div className="grid gap-2 p-4">
              {Array.from({ length: 6 }).map((_, i) => (
                <Skeleton key={i} className="h-10 w-full" />
              ))}
            </div>
          ) : events.isError ? (
            <div className="text-destructive p-8 text-center text-sm">
              加载失败：{(events.error as Error).message}
            </div>
          ) : !events.data?.length ? (
            <div className="text-muted-foreground p-10 text-center text-sm">
              暂无事件。发送一条审核请求，或放宽筛选条件。
            </div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-[104px]">时间</TableHead>
                  <TableHead>路径</TableHead>
                  <TableHead>模型</TableHead>
                  <TableHead>判定</TableHead>
                  <TableHead>分类</TableHead>
                  <TableHead className="w-[84px] text-right">延迟</TableHead>
                  <TableHead>内容预览</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {events.data.map((ev) => (
                  <TableRow
                    key={ev.id}
                    className="cursor-pointer"
                    onClick={() => setSelected(ev)}
                  >
                    <TableCell className="tabular text-xs" title={formatDateTime(ev.ts)}>
                      {formatRelativeTime(ev.ts)}
                    </TableCell>
                    <TableCell>
                      <Badge variant="outline" className="font-mono text-[11px]">
                        {ev.path.replace('/v1/', '')}
                      </Badge>
                    </TableCell>
                    <TableCell className="max-w-[200px] truncate font-mono text-xs">
                      {ev.model || '—'}
                    </TableCell>
                    <TableCell>{safetyBadge(ev)}</TableCell>
                    <TableCell>
                      {ev.categories?.length ? (
                        <div className="flex flex-wrap gap-1">
                          {ev.categories.slice(0, 2).map((c) => (
                            <Badge key={c} variant="secondary" className="text-[11px]">
                              {c}
                            </Badge>
                          ))}
                          {ev.categories.length > 2 && (
                            <Badge variant="outline" className="text-[11px]">
                              +{ev.categories.length - 2}
                            </Badge>
                          )}
                        </div>
                      ) : (
                        <span className="text-muted-foreground">—</span>
                      )}
                    </TableCell>
                    <TableCell className="tabular text-right text-xs">{ev.latency_ms} ms</TableCell>
                    <TableCell className="text-muted-foreground max-w-[260px] truncate text-xs">
                      {ev.prompt_preview || ev.prompt_hash}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </div>

        {!!events.data?.length && (
          <div className="text-muted-foreground border-t px-6 pt-3 text-xs">
            {formatNumber(events.data.length)} 条记录
            {events.dataUpdatedAt > 0 &&
              ` · 更新于 ${new Date(events.dataUpdatedAt).toLocaleTimeString('zh-CN', { hour12: false })}`}
          </div>
        )}
      </Card>

      <Sheet open={!!selected} onOpenChange={(open) => !open && setSelected(null)}>
        <SheetContent className="overflow-y-auto">
          {selected && (
            <>
              <SheetHeader>
                <SheetTitle className="flex items-center gap-2">
                  事件详情 {safetyBadge(selected)}
                </SheetTitle>
                <SheetDescription className="font-mono text-xs">{selected.id}</SheetDescription>
              </SheetHeader>
              <dl className="grid gap-4 px-6 pb-6 text-sm">
                <Field label="时间">{formatDateTime(selected.ts)}</Field>
                <Field label="路径" mono>
                  {selected.path}
                </Field>
                <Field label="模型" mono>
                  {selected.model || '—'}
                </Field>
                <Field label="解析 Profile" mono>
                  {selected.profile || '—'}
                </Field>
                <Field label="延迟">{selected.latency_ms} ms</Field>
                <Field label="内容长度">{formatNumber(selected.chars)} 字符</Field>
                <Field label="内容指纹" mono>
                  {selected.prompt_hash}
                </Field>
                {!!selected.categories?.length && (
                  <Field label="命中分类">
                    <div className="flex flex-wrap gap-1">
                      {selected.categories.map((c) => (
                        <Badge key={c} variant="secondary">
                          {c}
                        </Badge>
                      ))}
                    </div>
                  </Field>
                )}
                {selected.prompt_preview && (
                  <Field label="内容预览">
                    <p className="bg-muted rounded-md p-3 text-xs break-words whitespace-pre-wrap">
                      {selected.prompt_preview}
                    </p>
                  </Field>
                )}
                {selected.error && (
                  <Field label="错误">
                    <p className="border-destructive/30 bg-destructive/5 text-destructive rounded-md border p-3 font-mono text-xs break-all">
                      {selected.error}
                    </p>
                  </Field>
                )}
              </dl>
            </>
          )}
        </SheetContent>
      </Sheet>
    </>
  )
}

function Field({
  label,
  children,
  mono,
}: {
  label: string
  children: React.ReactNode
  mono?: boolean
}) {
  return (
    <div className="grid gap-1">
      <dt className="text-muted-foreground text-xs">{label}</dt>
      <dd className={mono ? 'font-mono text-xs break-all' : 'break-words'}>{children}</dd>
    </div>
  )
}
