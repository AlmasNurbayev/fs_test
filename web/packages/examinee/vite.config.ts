import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

import { apiProxy, CSP_NONCE_PLACEHOLDER } from '../../vite.shared.ts'

// Интерфейс тестируемого (решение 46): без UI-кита, свои лёгкие компоненты. Отдаётся nginx по /.
export default defineConfig({
  base: '/',
  plugins: [react()],
  html: { cspNonce: CSP_NONCE_PLACEHOLDER },
  server: { port: 5174, strictPort: true, proxy: apiProxy() },
  preview: { port: 4174, strictPort: true, proxy: apiProxy() },
})
