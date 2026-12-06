import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

import { apiProxy, CSP_NONCE_PLACEHOLDER } from '../../vite.shared.ts'

// Админка (решение 46): Ant Design 6, разделы грузятся лениво. Отдаётся nginx по /admin/.
export default defineConfig({
  base: '/admin/',
  plugins: [react()],
  html: { cspNonce: CSP_NONCE_PLACEHOLDER },
  server: { port: 5173, strictPort: true, proxy: apiProxy() },
  preview: { port: 4173, strictPort: true, proxy: apiProxy() },
  build: {
    // Swagger UI — отдельный ленивый чанк около 1,5 МБ, он грузится только администратору.
    chunkSizeWarningLimit: 2000,
  },
})
