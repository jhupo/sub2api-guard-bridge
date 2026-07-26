import { z } from 'zod'

/** Thrown for any non-2xx admin API response. */
export class ApiError extends Error {
  readonly status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

const BASE = '/admin/api'
const SESSION_KEY = 'gb-session'

/**
 * The HttpOnly cookie is the primary credential. This mirror exists only for
 * contexts that refuse to persist it (embedded webviews, cross-origin dev
 * servers): it is the same short-lived, revocable session id, sent as a header.
 * sessionStorage — not localStorage — so it dies with the tab.
 */
function storedSession(): string {
  try {
    return sessionStorage.getItem(SESSION_KEY) ?? ''
  } catch {
    return ''
  }
}

function rememberSession(id: string) {
  try {
    if (id) sessionStorage.setItem(SESSION_KEY, id)
    else sessionStorage.removeItem(SESSION_KEY)
  } catch {
    // storage disabled: the cookie still carries the session
  }
}

async function request<T>(path: string, schema: z.ZodType<T>, init?: RequestInit): Promise<T> {
  const headers: Record<string, string> = {}
  if (init?.body) headers['Content-Type'] = 'application/json'
  const session = storedSession()
  if (session) headers['X-Admin-Session'] = session

  const res = await fetch(`${BASE}${path}`, {
    credentials: 'same-origin',
    ...init,
    headers: { ...headers, ...(init?.headers as Record<string, string> | undefined) },
  })
  if (!res.ok) {
    let message = `HTTP ${res.status}`
    try {
      const body = await res.json()
      message = body?.error?.message ?? message
    } catch {
      // non-JSON error body; keep the status text
    }
    throw new ApiError(message, res.status)
  }
  return schema.parse(await res.json())
}

/* ---------- schemas (mirror the Go JSON shapes) ---------- */

export const sessionSchema = z.object({
  authenticated: z.boolean(),
  version: z.string().optional(),
  started_at: z.string().optional(),
  sessions: z.number().optional(),
})
export type Session = z.infer<typeof sessionSchema>

export const metricsSchema = z.object({
  total: z.number(),
  success: z.number(),
  errors: z.number(),
  limited: z.number(),
  fail_open: z.number(),
  inflight: z.number(),
  max_inflight: z.number(),
  avg_latency_ms: z.number(),
  p95_latency_ms: z.number(),
  qps: z.number(),
})
export type Metrics = z.infer<typeof metricsSchema>

export const labelCountSchema = z.object({ label: z.string(), count: z.number() })
export type LabelCount = z.infer<typeof labelCountSchema>

export const statsPointSchema = z.object({
  ts: z.string(),
  total: z.number(),
  safe: z.number(),
  controversial: z.number(),
  unsafe: z.number(),
  errors: z.number(),
  fail_open: z.number(),
  limited: z.number(),
  flagged: z.number(),
  avg_latency_ms: z.number(),
  max_latency_ms: z.number(),
})
export type StatsPoint = z.infer<typeof statsPointSchema>

export const statsSchema = z.object({
  window_minutes: z.number(),
  from: z.string(),
  to: z.string(),
  total: z.number(),
  safe: z.number(),
  controversial: z.number(),
  unsafe: z.number(),
  errors: z.number(),
  fail_open: z.number(),
  limited: z.number(),
  flagged: z.number(),
  flagged_rate: z.number(),
  error_rate: z.number(),
  avg_latency_ms: z.number(),
  max_latency_ms: z.number(),
  series: z.array(statsPointSchema),
  top_categories: z.array(labelCountSchema),
  top_models: z.array(labelCountSchema),
  by_path: z.array(labelCountSchema),
  by_profile: z.array(labelCountSchema),
})
export type Stats = z.infer<typeof statsSchema>

export const PROFILES = ['safety_guard_v3', 'content_safety_35', 'auto'] as const
export const FAIL_MODES = ['safe', 'reject'] as const
export const RECORD_MODES = ['all', 'hits', 'off'] as const

/**
 * Client-side validation mirrors runtime.ConfigView.Validate so the user gets
 * inline feedback; the server re-validates and stays the authority.
 */
export const configSchema = z.object({
  upstream_base_url: z
    .string()
    .trim()
    .min(1, '不能为空')
    .refine((v) => /^https?:\/\/.+/i.test(v), '必须是 http(s) URL'),
  upstream_timeout_ms: z.number().int().min(100, '最小 100').max(30000, '最大 30000'),
  max_inflight: z.number().int().min(1, '最小 1').max(100000, '最大 100000'),
  queue_wait_ms: z.number().int().min(0, '不能为负').max(30000, '最大 30000'),
  default_prompt_profile: z.enum(PROFILES),
  default_moderation_profile: z.enum(PROFILES),
  fail_mode: z.enum(FAIL_MODES),
  record_mode: z.enum(RECORD_MODES),
  record_preview_runes: z.number().int().min(0, '不能为负').max(2000, '最大 2000'),
  moderation_score_unsafe: z.number().min(0, '不能为负').max(1, '最大 1'),
  moderation_score_controversial: z.number().min(0, '不能为负').max(1, '最大 1'),
  moderation_score_safe: z.number().min(0, '不能为负').max(1, '最大 1'),
}).refine(
  (c) =>
    c.moderation_score_safe <= c.moderation_score_controversial &&
    c.moderation_score_controversial <= c.moderation_score_unsafe,
  { message: '需满足 safe ≤ controversial ≤ unsafe', path: ['moderation_score_controversial'] },
)
export type Config = z.infer<typeof configSchema>

export const eventSchema = z.object({
  id: z.string(),
  ts: z.string(),
  path: z.string(),
  model: z.string(),
  profile: z.string(),
  safety: z.string(),
  flagged: z.boolean(),
  categories: z.array(z.string()).optional(),
  chars: z.number(),
  latency_ms: z.number(),
  ok: z.boolean(),
  error: z.string().optional(),
  prompt_hash: z.string(),
  prompt_preview: z.string().optional(),
})
export type GuardEvent = z.infer<typeof eventSchema>

export const eventsSchema = z.object({ items: z.array(eventSchema).nullable() })

export interface EventFilters {
  path?: string
  safety?: string
  model?: string
  ok?: string
  flagged?: string
  limit?: number
}

/* ---------- endpoints ---------- */

export const api = {
  session: () => request('/session', sessionSchema),

  login: async (token: string) => {
    const res = await request(
      '/login',
      z.object({ ok: z.boolean(), expires_at: z.string(), session: z.string() }),
      { method: 'POST', body: JSON.stringify({ token }) },
    )
    // Tentatively mirror the session id for the header fallback…
    rememberSession(res.session)
    // …then probe whether the HttpOnly cookie alone authenticates. In a normal
    // browser it does, so we drop the JS-readable mirror and keep the session
    // id out of reach of any XSS. Only cookie-dropping contexts (embedded
    // webviews) fall through and retain the header fallback.
    try {
      const probe = await fetch(`${BASE}/session`, { credentials: 'same-origin' })
      if (probe.ok) {
        const body = await probe.json()
        if (body?.authenticated === true) rememberSession('')
      }
    } catch {
      // network hiccup: keep the mirror; it is revocable and expires in 12h
    }
    return res
  },

  logout: async () => {
    try {
      return await request('/logout', z.object({ ok: z.boolean() }), { method: 'POST' })
    } finally {
      // drop the local mirror even if the server call failed
      rememberSession('')
    }
  },

  metrics: () => request('/metrics', metricsSchema),

  stats: (minutes: number) => request(`/stats?minutes=${minutes}`, statsSchema),

  config: () => request('/config', configSchema),

  saveConfig: (cfg: Config) =>
    request('/config', configSchema, { method: 'PUT', body: JSON.stringify(cfg) }),

  events: async (filters: EventFilters): Promise<GuardEvent[]> => {
    const qs = new URLSearchParams()
    if (filters.path) qs.set('path', filters.path)
    if (filters.safety) qs.set('safety', filters.safety)
    if (filters.model) qs.set('model', filters.model)
    if (filters.ok) qs.set('ok', filters.ok)
    if (filters.flagged) qs.set('flagged', filters.flagged)
    qs.set('limit', String(filters.limit ?? 100))
    const data = await request(`/events?${qs}`, eventsSchema)
    return data.items ?? []
  },
}
