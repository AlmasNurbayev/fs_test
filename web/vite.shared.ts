// Общие настройки Vite для админки и интерфейса тестируемого.
import type { ProxyOptions } from 'vite'

/**
 * Прокси /api на API в режиме разработки (task dev). Адрес — API_URL, по умолчанию
 * http://127.0.0.1:8080. Заголовок Origin убирается: страница открыта на порту Vite, а API
 * сверяет Origin с PUBLIC_URL (CSRF). Без Origin API проверяет Sec-Fetch-Site: браузер шлёт
 * same-origin, потому что запрос идёт на тот же адрес Vite.
 */
export function apiProxy(): Record<string, ProxyOptions> {
  const target = process.env.API_URL ?? 'http://127.0.0.1:8080'
  return {
    '/api': {
      target,
      configure: (proxy) => {
        proxy.on('proxyReq', (req) => req.removeHeader('origin'))
      },
    },
  }
}

/**
 * Заглушка nonce для CSP: Vite ставит её в теги script, style и link и в
 * <meta property="csp-nonce">, а nginx заменяет на случайное значение в каждом ответе
 * (deploy/web/nginx.conf). По meta-тегу nonce находит Ant Design для своих стилей.
 */
export const CSP_NONCE_PLACEHOLDER = 'CSP_NONCE_PLACEHOLDER'
