import * as React from 'react'

/**
 * Minimal History-API router.
 *
 * The admin UI has three flat routes under a fixed base, so a full routing
 * library would add a dependency (and its advisory surface) for no benefit.
 */
const BASE = '/admin'

function currentRoute(): string {
  const path = window.location.pathname
  const rel = path.startsWith(BASE) ? path.slice(BASE.length) : path
  const trimmed = rel.replace(/^\/+|\/+$/g, '')
  return trimmed === '' ? 'dashboard' : trimmed
}

interface RouterValue {
  route: string
  navigate: (to: string) => void
}

const RouterContext = React.createContext<RouterValue>({ route: 'dashboard', navigate: () => {} })

export function RouterProvider({ children }: { children: React.ReactNode }) {
  const [route, setRoute] = React.useState(currentRoute)

  React.useEffect(() => {
    const onPop = () => setRoute(currentRoute())
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

  const navigate = React.useCallback((to: string) => {
    const target = to === 'dashboard' ? `${BASE}/` : `${BASE}/${to}`
    if (window.location.pathname !== target) {
      window.history.pushState({}, '', target)
    }
    setRoute(to)
  }, [])

  const value = React.useMemo(() => ({ route, navigate }), [route, navigate])
  return <RouterContext.Provider value={value}>{children}</RouterContext.Provider>
}

export function useRouter() {
  return React.useContext(RouterContext)
}
