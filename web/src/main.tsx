import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { Toaster } from 'sonner'
import { App } from '@/app'
import { ApiError } from '@/lib/api'
import { RouterProvider } from '@/lib/router'
import { ThemeProvider } from '@/lib/theme'
import '@/index.css'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 2000,
      refetchOnWindowFocus: true,
      // never retry auth failures — the session is simply gone
      retry: (count, error) => !(error instanceof ApiError && error.status === 401) && count < 2,
    },
  },
})

const root = document.getElementById('root')
if (!root) throw new Error('#root not found')

createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <RouterProvider>
          <App />
          <Toaster position="bottom-right" richColors closeButton />
        </RouterProvider>
      </ThemeProvider>
    </QueryClientProvider>
  </StrictMode>,
)
