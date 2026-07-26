import * as React from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { LogOut, Monitor, Moon, Sun } from 'lucide-react'
import { api, type Session } from '@/lib/api'
import { useRouter } from '@/lib/router'
import { useTheme, type Theme } from '@/lib/theme'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger } from '@/components/ui/select'

const NAV = [
  { key: 'dashboard', label: 'dashboard', hotkey: '1' },
  { key: 'logs', label: 'logs', hotkey: '2' },
  { key: 'settings', label: 'settings', hotkey: '3' },
] as const

const THEME_ICON: Record<Theme, React.ComponentType<{ className?: string }>> = {
  light: Sun,
  dark: Moon,
  system: Monitor,
}

function useClock() {
  const [now, setNow] = React.useState(() => new Date())
  React.useEffect(() => {
    const id = setInterval(() => setNow(new Date()), 1000)
    return () => clearInterval(id)
  }, [])
  return now.toLocaleTimeString('zh-CN', { hour12: false })
}

export function Layout({ children, session }: { children: React.ReactNode; session?: Session }) {
  const { route, navigate } = useRouter()
  const { theme, setTheme } = useTheme()
  const queryClient = useQueryClient()
  const clock = useClock()

  // liveness indicator for the status bar
  const health = useQuery({
    queryKey: ['metrics'],
    queryFn: api.metrics,
    refetchInterval: 5000,
  })
  const online = health.isSuccess && !health.isError

  const logout = useMutation({
    mutationFn: api.logout,
    onSettled: () => queryClient.invalidateQueries({ queryKey: ['session'] }),
  })

  // number keys jump between panes, like a TUI
  React.useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.metaKey || e.ctrlKey || e.altKey) return
      const target = e.target as HTMLElement | null
      if (target && /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName)) return
      const hit = NAV.find((n) => n.hotkey === e.key)
      if (hit) navigate(hit.key)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [navigate])

  const ThemeIcon = THEME_ICON[theme]

  return (
    <div className="flex min-h-svh flex-col">
      <header className="bg-background/85 sticky top-0 z-30 border-b backdrop-blur">
        <div className="mx-auto flex h-11 max-w-7xl items-center gap-3 px-3 sm:px-5">
          <div className="flex min-w-0 items-center gap-2">
            <span className="text-term" aria-hidden>
              ▊
            </span>
            <span className="truncate text-sm font-semibold">guard-bridge</span>
          </div>

          {/* terminal tab strip */}
          <nav className="flex flex-1 items-stretch self-stretch overflow-x-auto">
            {NAV.map((item) => {
              const active = route === item.key
              return (
                <button
                  key={item.key}
                  type="button"
                  onClick={() => navigate(item.key)}
                  aria-current={active ? 'page' : undefined}
                  className={cn(
                    'group relative inline-flex shrink-0 cursor-pointer items-center gap-1.5 px-3 text-sm transition-colors',
                    active
                      ? 'text-foreground'
                      : 'text-muted-foreground hover:text-foreground',
                  )}
                >
                  <span className="text-muted-foreground/70 text-xs">[{item.hotkey}]</span>
                  {item.label}
                  <span
                    className={cn(
                      'absolute inset-x-2 -bottom-px h-0.5 rounded-full transition-colors',
                      active ? 'bg-term' : 'bg-transparent',
                    )}
                  />
                </button>
              )
            })}
          </nav>

          <div className="flex items-center gap-1.5">
            <Select value={theme} onValueChange={(v) => setTheme(v as Theme)}>
              <SelectTrigger size="sm" className="w-auto gap-1.5 px-2.5" aria-label="切换主题">
                <ThemeIcon className="size-4" />
              </SelectTrigger>
              <SelectContent align="end">
                <SelectItem value="light">light</SelectItem>
                <SelectItem value="dark">dark</SelectItem>
                <SelectItem value="system">system</SelectItem>
              </SelectContent>
            </Select>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => logout.mutate()}
              disabled={logout.isPending}
            >
              <LogOut />
              <span className="hidden sm:inline">exit</span>
            </Button>
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-7xl flex-1 px-3 py-4 sm:px-5">{children}</main>

      {/* TUI status bar */}
      <footer className="bg-muted/50 sticky bottom-0 z-20 border-t backdrop-blur">
        <div className="text-muted-foreground mx-auto flex h-7 max-w-7xl items-center gap-3 px-3 text-[11px] sm:px-5">
          <span className="flex items-center gap-1.5">
            <span
              className={cn(
                'size-1.5 rounded-full',
                online ? 'bg-safe' : 'bg-unsafe',
              )}
              aria-hidden
            />
            {online ? 'online' : 'offline'}
          </span>
          <span className="text-border">│</span>
          <span className="tabular">
            inflight {health.data ? `${health.data.inflight}/${health.data.max_inflight}` : '—'}
          </span>
          <span className="text-border hidden sm:inline">│</span>
          <span className="hidden sm:inline">
            {session?.sessions !== undefined ? `${session.sessions} sessions` : ''}
          </span>
          <span className="ml-auto flex items-center gap-3">
            {session?.version && <span className="hidden sm:inline">{session.version}</span>}
            <span className="text-border hidden sm:inline">│</span>
            <span className="tabular">{clock}</span>
          </span>
        </div>
      </footer>
    </div>
  )
}
