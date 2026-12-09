import { describe, expect, it } from 'vitest'

import { canCommit, countRows, errorLines, fileErrorCode, uploadBody, type ImportRow } from './importUtils'

const row = (line: number, action: ImportRow['action'], problems: ImportRow['problems'] = []): ImportRow => ({
  line,
  action,
  question_id: null,
  text: `Вопрос ${line}`,
  type: 'single',
  options_count: 2,
  problems,
})
const bad = { row: 0, column: 'Вопрос', code: 'any_language' }
const warn = { row: 0, column: 'ID', code: 'id_skipped', warning: true }

describe('countRows', () => {
  const rows = [row(2, 'create'), row(3, 'update'), row(4, 'skip', [warn]), row(5, 'create', [bad]), row(6, 'create', [warn])]

  it('считает создаваемые, обновляемые, пропущенные и ошибочные строки', () => {
    expect(countRows(rows, new Set())).toEqual({ create: 2, update: 1, skip: 1, errors: 1 })
  })

  it('исключённая строка с ошибкой не мешает загрузке и считается пропущенной', () => {
    const c = countRows(rows, new Set([5]))
    expect(c).toEqual({ create: 2, update: 1, skip: 2, errors: 0 })
    expect(canCommit(c)).toBe(true)
  })

  it('с ошибкой в строке загрузить нельзя', () => {
    expect(canCommit(countRows(rows, new Set()))).toBe(false)
  })

  it('если все строки исключены, загружать нечего', () => {
    expect(canCommit(countRows([row(2, 'create')], new Set([2])))).toBe(false)
  })

  it('предупреждение не считается ошибкой', () => {
    expect(errorLines(rows)).toEqual([5])
  })
})

describe('fileErrorCode', () => {
  it('берёт code из details', () => {
    expect(fileErrorCode({ code: 'zip_no_xlsx' })).toBe('zip_no_xlsx')
    expect(fileErrorCode(undefined)).toBeUndefined()
    expect(fileErrorCode({ code: 5 })).toBeUndefined()
  })
})

describe('uploadBody', () => {
  it('кладёт файл последним и пропускает пустые поля', () => {
    const file = new File(['x'], 'q.xlsx')
    const form = uploadBody(
      { mode: 'add', ownerClientId: null, topicId: 7, softwareId: 3, versionFromId: 11, versionToId: null },
      file,
    )
    expect([...form.keys()]).toEqual(['mode', 'topic_id', 'software_id', 'version_from_id', 'file'])
    expect(form.get('topic_id')).toBe('7')
  })
})
