// Проверка актуальности TS-типов (NFR-M-1): schema.d.ts должен совпадать с тем, что
// генератор выдаёт из api/openapi.yaml сейчас. Если нет — npm run gen:api и закоммитить.
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const committed = 'packages/shared/src/api/schema.d.ts'
const dir = mkdtempSync(join(tmpdir(), 'fs-api-types-'))
try {
  const fresh = join(dir, 'schema.d.ts')
  execFileSync('npx', ['openapi-typesafe', '../api/openapi.yaml', '-o', fresh], { stdio: ['ignore', 'ignore', 'inherit'] })
  if (readFileSync(fresh, 'utf8') !== readFileSync(committed, 'utf8')) {
    console.error(`${committed} устарел: выполните npm run gen:api в web/ и закоммитьте результат.`)
    process.exit(1)
  }
  console.log('TS-типы API актуальны.')
} finally {
  rmSync(dir, { recursive: true, force: true })
}
