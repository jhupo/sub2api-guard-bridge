import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { z } from 'zod'
import { LoaderCircle } from 'lucide-react'
import { api, ApiError } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Prompt, TerminalWindow } from '@/components/terminal'

const loginSchema = z.object({
  token: z.string().min(1, '请输入管理令牌'),
})
type LoginValues = z.infer<typeof loginSchema>

const BANNER = String.raw`  ____                     _   ____       _     _
 / ___|_   _  __ _ _ __ __| | | __ ) _ __(_) __| | __ _  ___
| |  _| | | |/ _' | '__/ _' | |  _ \| '__| |/ _' |/ _' |/ _ \
| |_| | |_| | (_| | | | (_| | | |_) | |  | | (_| | (_| |  __/
 \____|\__,_|\__,_|_|  \__,_| |____/|_|  |_|\__,_|\__, |\___|
                                                  |___/`

export function LoginPage() {
  const queryClient = useQueryClient()
  const form = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { token: '' },
  })

  const login = useMutation({
    mutationFn: (values: LoginValues) => api.login(values.token),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['session'] })
    },
    onError: (err) => {
      const message =
        err instanceof ApiError && err.status === 429
          ? '尝试过于频繁，请稍后再试'
          : err instanceof Error
            ? err.message
            : '登录失败'
      form.setError('token', { message })
    },
  })

  return (
    <div className="flex min-h-svh items-center justify-center p-4">
      <TerminalWindow
        title="guard-bridge — admin login"
        className="w-full max-w-xl"
        bodyClassName="p-5"
      >
        <pre className="text-term mb-4 overflow-x-auto text-[10px] leading-tight select-none sm:text-xs">
          {BANNER}
        </pre>
        <div className="text-muted-foreground mb-4 text-xs">
          sub2api 安全网关 · 页面与 API 均需鉴权。请输入 ADMIN_TOKEN。
        </div>

        <form onSubmit={form.handleSubmit((v) => login.mutate(v))} className="grid gap-3">
          <Prompt path="~">auth --login</Prompt>
          <div className="grid gap-1.5">
            <Input
              type="password"
              autoComplete="current-password"
              placeholder="ADMIN_TOKEN"
              autoFocus
              aria-invalid={!!form.formState.errors.token}
              {...form.register('token')}
            />
            {form.formState.errors.token && (
              <p className="text-destructive text-xs">
                <span className="text-destructive">error:</span>{' '}
                {form.formState.errors.token.message}
              </p>
            )}
          </div>
          <Button type="submit" disabled={login.isPending} className="justify-self-start">
            {login.isPending && <LoaderCircle className="animate-spin" />}
            {login.isPending ? 'authenticating…' : '$ 登录'}
          </Button>
        </form>
      </TerminalWindow>
    </div>
  )
}
