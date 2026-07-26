import * as React from 'react'
import { useForm, Controller } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { LoaderCircle, RotateCcw, TriangleAlert } from 'lucide-react'
import { toast } from 'sonner'
import { api, configSchema, type Config, FAIL_MODES, PROFILES, RECORD_MODES } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

const PROFILE_LABELS: Record<(typeof PROFILES)[number], string> = {
  safety_guard_v3: 'safety_guard_v3（Nemotron Safety Guard）',
  content_safety_35: 'content_safety_35（Nemotron Content Safety）',
  auto: 'auto（自动探测）',
}

export function SettingsPage() {
  const queryClient = useQueryClient()
  const config = useQuery({ queryKey: ['config'], queryFn: api.config })

  const form = useForm<Config>({
    resolver: zodResolver(configSchema),
    values: config.data,
  })

  const save = useMutation({
    mutationFn: api.saveConfig,
    onSuccess: (saved) => {
      queryClient.setQueryData(['config'], saved)
      form.reset(saved)
      toast.success('配置已保存并立即生效')
    },
    onError: (err) => toast.error(`保存失败：${(err as Error).message}`),
  })

  const failMode = form.watch('fail_mode')

  if (config.isPending) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>运行时配置</CardTitle>
        </CardHeader>
        <CardContent className="grid gap-4 sm:grid-cols-2">
          {Array.from({ length: 8 }).map((_, i) => (
            <Skeleton key={i} className="h-16 w-full" />
          ))}
        </CardContent>
      </Card>
    )
  }

  if (config.isError) {
    return (
      <Card>
        <CardContent className="text-destructive py-8 text-center text-sm">
          配置加载失败：{(config.error as Error).message}
        </CardContent>
      </Card>
    )
  }

  return (
    <form onSubmit={form.handleSubmit((v) => save.mutate(v))}>
      <Card>
        <CardHeader>
          <CardTitle>运行时配置</CardTitle>
          <CardDescription>
            保存后立即生效（热更新），不会写回环境变量；重启后回到 env 的值。
          </CardDescription>
        </CardHeader>
        <CardContent className="grid gap-5">
          <div className="grid gap-5 sm:grid-cols-2">
            <Field
              label="上游地址"
              hint="UPSTREAM_BASE_URL"
              error={form.formState.errors.upstream_base_url?.message}
            >
              <Input
                placeholder="https://integrate.api.nvidia.com/v1"
                aria-invalid={!!form.formState.errors.upstream_base_url}
                {...form.register('upstream_base_url')}
              />
            </Field>

            <Field
              label="上游超时（毫秒）"
              hint="需低于 sub2api 节点超时（默认 3000）"
              error={form.formState.errors.upstream_timeout_ms?.message}
            >
              <Input
                type="number"
                min={100}
                max={30000}
                aria-invalid={!!form.formState.errors.upstream_timeout_ms}
                {...form.register('upstream_timeout_ms', { valueAsNumber: true })}
              />
            </Field>

            <Field
              label="最大并发"
              hint="超过即返回 503，保护上游配额"
              error={form.formState.errors.max_inflight?.message}
            >
              <Input
                type="number"
                min={1}
                max={100000}
                aria-invalid={!!form.formState.errors.max_inflight}
                {...form.register('max_inflight', { valueAsNumber: true })}
              />
            </Field>

            <Field
              label="排队等待（毫秒）"
              hint="0 = 立即失败，不排队"
              error={form.formState.errors.queue_wait_ms?.message}
            >
              <Input
                type="number"
                min={0}
                max={30000}
                aria-invalid={!!form.formState.errors.queue_wait_ms}
                {...form.register('queue_wait_ms', { valueAsNumber: true })}
              />
            </Field>

            <Field label="失败模式" hint="上游不可用时的处理方式">
              <Controller
                control={form.control}
                name="fail_mode"
                render={({ field }) => (
                  <Select value={field.value} onValueChange={field.onChange}>
                    <SelectTrigger className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {FAIL_MODES.map((mode) => (
                        <SelectItem key={mode} value={mode}>
                          {mode === 'safe' ? 'safe（放行，默认）' : 'reject（拒绝请求）'}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              />
            </Field>

            <Field label="记录模式" hint="审计事件的落盘范围">
              <Controller
                control={form.control}
                name="record_mode"
                render={({ field }) => (
                  <Select value={field.value} onValueChange={field.onChange}>
                    <SelectTrigger className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {RECORD_MODES.map((mode) => (
                        <SelectItem key={mode} value={mode}>
                          {mode === 'all'
                            ? 'all（全部记录）'
                            : mode === 'hits'
                              ? 'hits（仅命中、错误与 fail-open）'
                              : 'off（关闭记录）'}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              />
            </Field>

            <Field label="对话审核 Profile" hint="/v1/chat/completions 模型未识别时使用">
              <Controller
                control={form.control}
                name="default_prompt_profile"
                render={({ field }) => (
                  <Select value={field.value} onValueChange={field.onChange}>
                    <SelectTrigger className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {PROFILES.map((p) => (
                        <SelectItem key={p} value={p}>
                          {PROFILE_LABELS[p]}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              />
            </Field>

            <Field label="Moderation Profile" hint="/v1/moderations 模型未识别时使用">
              <Controller
                control={form.control}
                name="default_moderation_profile"
                render={({ field }) => (
                  <Select value={field.value} onValueChange={field.onChange}>
                    <SelectTrigger className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {PROFILES.map((p) => (
                        <SelectItem key={p} value={p}>
                          {PROFILE_LABELS[p]}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              />
            </Field>

            <Field
              label="预览保留字符数"
              hint="0 = 不在审计日志中保留原文预览"
              error={form.formState.errors.record_preview_runes?.message}
            >
              <Input
                type="number"
                min={0}
                max={2000}
                aria-invalid={!!form.formState.errors.record_preview_runes}
                {...form.register('record_preview_runes', { valueAsNumber: true })}
              />
            </Field>
          </div>

          <div className="grid gap-3 rounded-lg border p-4">
            <div>
              <div className="text-sm font-medium">内容审核分数档位</div>
              <p className="text-muted-foreground mt-0.5 text-xs">
                上游 guard 只给分类结论，sub2api 用它自己的阈值判定 <code>category_scores</code>。
                这三档决定我们把 unsafe / controversial / safe 编码成多大的分数。默认阈值无关（unsafe=1 越过任何阈值），
                需满足 safe ≤ controversial ≤ unsafe。
              </p>
            </div>
            <div className="grid gap-4 sm:grid-cols-3">
              <Field
                label="unsafe 分数"
                hint="建议 1.0（越过任意阈值）"
                error={form.formState.errors.moderation_score_unsafe?.message}
              >
                <Input
                  type="number"
                  step="0.01"
                  min={0}
                  max={1}
                  aria-invalid={!!form.formState.errors.moderation_score_unsafe}
                  {...form.register('moderation_score_unsafe', { valueAsNumber: true })}
                />
              </Field>
              <Field
                label="controversial 分数"
                hint="默认 0.5（低于 sub2api 默认阈值）"
                error={form.formState.errors.moderation_score_controversial?.message}
              >
                <Input
                  type="number"
                  step="0.01"
                  min={0}
                  max={1}
                  aria-invalid={!!form.formState.errors.moderation_score_controversial}
                  {...form.register('moderation_score_controversial', { valueAsNumber: true })}
                />
              </Field>
              <Field
                label="safe 分数"
                hint="默认 0"
                error={form.formState.errors.moderation_score_safe?.message}
              >
                <Input
                  type="number"
                  step="0.01"
                  min={0}
                  max={1}
                  aria-invalid={!!form.formState.errors.moderation_score_safe}
                  {...form.register('moderation_score_safe', { valueAsNumber: true })}
                />
              </Field>
            </div>
          </div>

          {failMode === 'safe' && (
            <div className="border-failopen/40 bg-failopen/5 flex items-start gap-3 rounded-lg border p-3 text-sm">
              <TriangleAlert className="text-failopen mt-0.5 size-4 shrink-0" />
              <div>
                <span className="text-failopen font-medium">fail-open 已启用</span>
                <span className="text-muted-foreground">
                　上游不可用时请求会被直接放行（未经审核），这类请求在仪表盘和审计日志中标记为
                  fail-open，且在 hits 模式下也始终记录。
                </span>
              </div>
            </div>
          )}

          <div className="flex flex-wrap items-center gap-2">
            <Button type="submit" disabled={save.isPending || !form.formState.isDirty}>
              {save.isPending && <LoaderCircle className="animate-spin" />}
              保存配置
            </Button>
            <Button
              type="button"
              variant="outline"
              onClick={() => config.refetch().then((r) => r.data && form.reset(r.data))}
            >
              <RotateCcw />
              重新载入
            </Button>
            {form.formState.isDirty && (
              <span className="text-muted-foreground text-xs">有未保存的修改</span>
            )}
          </div>
        </CardContent>
      </Card>
    </form>
  )
}

function Field({
  label,
  hint,
  error,
  children,
}: {
  label: string
  hint?: string
  error?: string
  children: React.ReactNode
}) {
  return (
    <div className="grid gap-2">
      <Label className="flex-col items-start gap-0.5">
        {label}
        {hint && <span className="text-muted-foreground text-xs font-normal">{hint}</span>}
      </Label>
      {children}
      {error && <p className="text-destructive text-xs">{error}</p>}
    </div>
  )
}
