import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// `npm run build` writes the UI to dist/, which the Go binary embeds.
// `npm run dev` serves it with hot reload, sending /api, and the pages of
// artifacts, to Swarble on :7700.
export default defineConfig({
  plugins: [react()],
  server: { proxy: { '/api': 'http://127.0.0.1:7700', '/artifact/': 'http://127.0.0.1:7700' } },
})
