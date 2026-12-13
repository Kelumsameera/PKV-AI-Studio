import { readFileSync } from 'node:fs'
import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

const data = path.join(process.env.LOCALAPPDATA ?? '.', 'PKV-AI-Studio')

// The proxy adds the API token, so it never reaches frontend code. The Go server
// still checks Origin, which stops other websites from using the proxy.
function token() {
  try {
    return readFileSync(path.join(data, 'api-token'), 'utf8').trim()
  } catch {
    return ''
  }
}

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: { alias: { '@': path.resolve(import.meta.dirname, 'src') } },
  cacheDir: path.join(data, 'Cache', 'vite'),
  build: { outDir: 'dist', target: 'chrome120' },
  server: {
    host: '127.0.0.1',
    port: 5173,
    strictPort: true,
    // The list of looks lives with the Go core.
    fs: { allow: ['.', '../internal/project'] },
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:7823',
        changeOrigin: true,
        configure: (proxy) => {
          proxy.on('proxyReq', (req) => req.setHeader('Authorization', `Bearer ${token()}`))
        },
      },
    },
  },
})
