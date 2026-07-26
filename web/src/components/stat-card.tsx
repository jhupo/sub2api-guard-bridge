import * as React from 'react'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'

interface StatCardProps {
  label: string
  value: React.ReactNode
  hint?: React.ReactNode
  icon?: React.ReactNode
  tone?: 'default' | 'safe' | 'caution' | 'unsafe' | 'failopen'
  loading?: boolean
}

const toneText = {
  default: 'text-foreground',
  safe: 'text-safe',
  caution: 'text-caution',
  unsafe: 'text-unsafe',
  failopen: 'text-failopen',
} as const

export function StatCard({ label, value, hint, icon, tone = 'default', loading }: StatCardProps) {
  return (
    <Card className="gap-0 py-4">
      <div className="flex items-start justify-between gap-2 px-4">
        <span className="text-muted-foreground text-xs font-medium">{label}</span>
        {icon && <span className="text-muted-foreground [&_svg]:size-4">{icon}</span>}
      </div>
      <div className="px-4">
        {loading ? (
          <Skeleton className="mt-2 h-8 w-24" />
        ) : (
          <div className={cn('mt-1 text-2xl font-semibold tracking-tight tabular', toneText[tone])}>
            {value}
          </div>
        )}
        {hint && !loading && <div className="text-muted-foreground mt-0.5 text-xs tabular">{hint}</div>}
      </div>
    </Card>
  )
}
