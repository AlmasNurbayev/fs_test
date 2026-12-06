// Контроль размера сборки (этап 0): сколько JS и CSS в gzip грузит первая страница каждого
// интерфейса — точка входа, её статические зависимости (modulepreload) и стили из index.html.
// Ленивые разделы (Swagger UI и др.) не считаются. Запуск после npm run build.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { gzipSync } from 'node:zlib'

// Страницы сборки и бюджеты в КБ gzip (JS и CSS, без картинок). Интерфейс тестируемого — лёгкий
// (решение 46, 48).
const pages = [
  { name: 'admin', html: 'admin/index.html', budget: 500 },
  { name: 'examinee', html: 'index.html', budget: 300 },
]

let failed = false
for (const { name, html, budget } of pages) {
  const text = readFileSync(join('dist', html), 'utf8')
  const files = [...text.matchAll(/(?:src|href)="\/([^"]+\.(?:js|css))"/g)].map((m) => m[1] ?? '')
  let total = 0
  for (const f of files) total += gzipSync(readFileSync(join('dist', f))).length
  const kb = total / 1024
  const ok = kb <= budget
  failed ||= !ok
  console.log(`${ok ? 'OK  ' : 'FAIL'} ${name}: ${kb.toFixed(1)} КБ gzip при бюджете ${budget} КБ (${files.length} файлов)`)
}
if (failed) {
  console.error('Сборка превысила бюджет: найдите, что выросло (npx vite build --sourcemap), или обоснуйте новый бюджет.')
  process.exit(1)
}
