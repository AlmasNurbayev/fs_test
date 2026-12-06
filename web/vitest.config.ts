import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// Unit-тесты всех пакетов: npm test.
export default defineConfig({
  plugins: [react()],
  test: {
    environment: 'jsdom',
    include: ['packages/*/src/**/*.test.{ts,tsx}'],
    setupFiles: ['./vitest.setup.ts'],
  },
})
