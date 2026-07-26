// vite's emptyOutDir wipes the committed placeholder that keeps the Go
// `//go:embed all:dist` target non-empty on a fresh checkout. Re-create it
// after every build so `git status` stays clean and source builds still compile.
import { writeFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, resolve } from 'node:path'

const here = dirname(fileURLToPath(import.meta.url))
const keep = resolve(here, '..', '..', 'internal', 'web', 'dist', '.gitkeep')
writeFileSync(
  keep,
  'built SPA is emitted here by vite; this keeps the go:embed target non-empty\n',
)
