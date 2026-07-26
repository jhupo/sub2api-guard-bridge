import * as React from 'react'
import { cn } from '@/lib/utils'

/**
 * A framed "terminal window": a title bar with traffic-light dots and a
 * monospace path, over a bordered body. Used for the console shell and login.
 */
export function TerminalWindow({
  title,
  children,
  className,
  bodyClassName,
  right,
}: {
  title: React.ReactNode
  children: React.ReactNode
  className?: string
  bodyClassName?: string
  right?: React.ReactNode
}) {
  return (
    <div
      className={cn(
        'bg-card overflow-hidden rounded-lg border shadow-sm',
        className,
      )}
    >
      <div className="bg-muted/60 flex h-9 items-center gap-2 border-b px-3">
        <div className="flex items-center gap-1.5" aria-hidden>
          <span className="size-2.5 rounded-full bg-unsafe/80" />
          <span className="size-2.5 rounded-full bg-caution/80" />
          <span className="size-2.5 rounded-full bg-safe/80" />
        </div>
        <span className="text-muted-foreground ml-2 truncate text-xs">{title}</span>
        {right && <div className="ml-auto">{right}</div>}
      </div>
      <div className={cn('p-4', bodyClassName)}>{children}</div>
    </div>
  )
}

/** A shell prompt line: `guard@bridge:~$ …`. */
export function Prompt({
  path = '~',
  children,
  cursor,
  className,
}: {
  path?: string
  children?: React.ReactNode
  cursor?: boolean
  className?: string
}) {
  return (
    <div className={cn('flex items-baseline gap-1.5 text-sm', className)}>
      <span className="text-term shrink-0 select-none">
        guard@bridge<span className="text-muted-foreground">:</span>
        <span className="text-primary">{path}</span>
        <span className="text-muted-foreground">$</span>
      </span>
      <span className={cursor ? 'term-cursor' : undefined}>{children}</span>
    </div>
  )
}

/** Section label rendered like a comment header: `// LABEL`. */
export function SectionLabel({
  children,
  className,
}: {
  children: React.ReactNode
  className?: string
}) {
  return (
    <span
      className={cn(
        'text-muted-foreground text-xs tracking-wide uppercase',
        className,
      )}
    >
      <span className="text-term">//</span> {children}
    </span>
  )
}
