import { fileURLToPath } from 'node:url'

import optimizeLocales from '@react-aria/optimize-locales-plugin'
import react from '@vitejs/plugin-react'
import type { Connect, Plugin } from 'vite'
import { defineConfig } from 'vitest/config'

// Фронтенд — один пакет, две страницы (решение 46):
//   /        — интерфейс тестируемого (index.html, src/examinee), без UI-кита;
//   /admin/  — админка (admin/index.html, src/admin) на React Aria со своим CSS, разделы грузятся лениво.
// Общий код — src/shared (импорт @shared/...). Граница «тестируемый не тянет админку и
// React Aria» проверяется Oxlint (.oxlintrc.json) и бюджетом размера (scripts/check-size.js).

// Адрес API для прокси /api в dev (task dev задаёт API_URL из API_PORT).
const apiUrl = process.env.API_URL ?? 'http://127.0.0.1:8080'
const proxy = { '/api': apiUrl }

/**
 * Глубокие ссылки админки (/admin/users/5) в dev и preview отдают admin/index.html, иначе
 * Vite вернул бы страницу тестируемого. На сервере то же делает nginx (deploy/web/nginx.conf).
 */
function adminFallback(): Plugin {
  const rewrite: Connect.NextHandleFunction = (req, _res, next) => {
    const path = (req.url ?? '').split('?')[0] ?? ''
    if (/^\/admin(\/[^.]*)?$/.test(path)) req.url = '/admin/index.html'
    next()
  }
  return {
    name: 'fs-admin-fallback',
    configureServer: (server) => void server.middlewares.use(rewrite),
    configurePreviewServer: (server) => void server.middlewares.use(rewrite),
  }
}

export default defineConfig({
  plugins: [
    react(),
    adminFallback(),
    // Из встроенных строк React Aria (подписи для экранных дикторов, даты) — только русские: −50 КБ.
    { ...optimizeLocales.vite({ locales: ['ru-RU'] }), enforce: 'pre' },
  ],
  resolve: { tsconfigPaths: true },
  server: { port: 5173, strictPort: true, proxy },
  preview: { port: 4173, strictPort: true, proxy },
  build: {
    rolldownOptions: {
      input: {
        examinee: fileURLToPath(new URL('index.html', import.meta.url)),
        admin: fileURLToPath(new URL('admin/index.html', import.meta.url)),
      },
    },
    // Swagger UI — отдельный ленивый чанк около 1,5 МБ, он грузится только администратору.
    chunkSizeWarningLimit: 2000,
  },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.{ts,tsx}'],
    setupFiles: ['./vitest.setup.ts'],
  },
})
