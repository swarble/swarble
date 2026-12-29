import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// `npm run build` writes the UI to dist/, which the Go binary embeds.
// `npm run dev` serves it with hot reload, sending /api, and the pages of
// artifacts, to the Swarble that `make run` runs, on :7711.
export default defineConfig({
  plugins: [react()],
  server: { proxy: { '/api': 'http://127.0.0.1:7711', '/artifact/': 'http://127.0.0.1:7711' } },
})
