import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { fileURLToPath, URL } from 'node:url'

// The SPA is served by the Go binary from /admin/ and embedded via go:embed,
// so it builds straight into internal/web/dist with a matching base path.
export default defineConfig({
  base: '/admin/',
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  build: {
    outDir: '../internal/web/dist',
    emptyOutDir: true,
    sourcemap: false,
  },
  server: {
    port: 5173,
    // dev mode talks to a locally running guard-bridge
    proxy: {
      '/admin/api': { target: 'http://127.0.0.1:18000', changeOrigin: true },
      '/healthz': { target: 'http://127.0.0.1:18000', changeOrigin: true },
    },
  },
})
