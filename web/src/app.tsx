import { lazy, Suspense } from 'react'
import { useQuery } from '@tanstack/react-query'
import { LoaderCircle } from 'lucide-react'
import { api, ApiError } from '@/lib/api'
import { useRouter } from '@/lib/router'
import { Layout } from '@/components/layout'
import { LoginPage } from '@/pages/login'
import { LogsPage } from '@/pages/logs'
import { SettingsPage } from '@/pages/settings'

// the dashboard pulls in the charting library; keep it out of the initial bundle
const DashboardPage = lazy(() =>
  import('@/pages/dashboard').then((m) => ({ default: m.DashboardPage })),
)

function PageSpinner() {
  return (
    <div className="text-muted-foreground flex min-h-[60vh] items-center justify-center">
      <LoaderCircle className="size-5 animate-spin" />
    </div>
  )
}

export function App() {
  const { route } = useRouter()

  const session = useQuery({
    queryKey: ['session'],
    queryFn: api.session,
    // a 401 means "show the login form", not "retry"
    retry: (count, error) => !(error instanceof ApiError && error.status === 401) && count < 2,
  })

  if (session.isPending) {
    return (
      <div className="text-muted-foreground flex min-h-svh items-center justify-center">
        <LoaderCircle className="size-5 animate-spin" />
      </div>
    )
  }

  if (!session.data?.authenticated) {
    return <LoginPage />
  }

  return (
    <Layout session={session.data}>
      <Suspense fallback={<PageSpinner />}>
        {route === 'logs' ? (
          <LogsPage />
        ) : route === 'settings' ? (
          <SettingsPage />
        ) : (
          <DashboardPage />
        )}
      </Suspense>
    </Layout>
  )
}
