// Контроль размера сборки (этап 0): сколько JS и CSS в gzip грузит первая страница каждого
// интерфейса — точка входа, её статические зависимости (modulepreload) и стили из index.html.
// Ленивые разделы (Swagger UI и др.) не считаются. Запуск после npm run build.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { gzipSync } from 'node:zlib'

// Бюджеты в КБ gzip. Интерфейс тестируемого должен оставаться лёгким (решение 46, 48).
const budgets = { admin: 330, examinee: 120 }

let failed = false
for (const [app, budget] of Object.entries(budgets)) {
  const dist = join('packages', app, 'dist')
  const html = readFileSync(join(dist, 'index.html'), 'utf8')
  const files = [...html.matchAll(/(?:src|href)="([^"]+\.(?:js|css))"/g)].map((m) => m[1])
  let total = 0
  for (const f of files) {
    const rel = f.replace(/^\/(admin\/)?/, '')
    total += gzipSync(readFileSync(join(dist, rel))).length
  }
  const kb = total / 1024
  const ok = kb <= budget
  failed ||= !ok
  console.log(`${ok ? 'OK  ' : 'FAIL'} ${app}: ${kb.toFixed(1)} КБ gzip при бюджете ${budget} КБ (${files.length} файлов)`)
}
if (failed) {
  console.error('Сборка превысила бюджет: найдите, что выросло (npx vite build --sourcemap), или обоснуйте новый бюджет.')
  process.exit(1)
}
