// Помощники компонентных тестов: подмена fetch ответами API.
import { vi } from 'vitest'

export interface Reply {
  status: number
  body?: unknown
  headers?: Record<string, string>
}

/** Подменяет fetch: handler получает запрос и возвращает ответ API. */
export function mockApi(handler: (req: Request) => Reply | Promise<Reply>) {
  const spy = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const req = input instanceof Request ? input : new Request(new URL(String(input), 'http://localhost'), init)
    const r = await handler(req)
    return new Response(r.body === undefined ? null : JSON.stringify(r.body), {
      status: r.status,
      headers: { 'Content-Type': 'application/json', ...r.headers },
    })
  })
  vi.stubGlobal('fetch', spy)
  return spy
}
