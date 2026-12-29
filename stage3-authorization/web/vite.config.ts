import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// The browser talks to one origin; /api is forwarded to the Go server.
declare const process: { env: Record<string, string | undefined> }
const proxy = { '/api': process.env.API_TARGET ?? 'http://127.0.0.1:8083' }

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: { port: 5183, strictPort: true, proxy },
  preview: { port: 5183, strictPort: true, proxy },
})
