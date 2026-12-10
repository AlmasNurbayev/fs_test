import { describe, expect, it } from 'vitest'

import { canCommit, cleanLines, countRows, excludedLines, fileErrorCode, uploadBody, type ImportRow } from './importUtils'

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

describe('отмеченные строки', () => {
  const rows = [row(2, 'create'), row(3, 'update'), row(4, 'skip', [warn]), row(5, 'create', [bad]), row(6, 'create', [warn])]

  it('отметить можно только строки без ошибок и не пропущенные', () => {
    expect(cleanLines(rows)).toEqual([2, 3, 6])
  })

  it('считает создаваемые, обновляемые и пропущенные строки', () => {
    expect(countRows(rows, new Set(cleanLines(rows)))).toEqual({ create: 2, update: 1, unchanged: 0, skip: 2 })
    expect(countRows(rows, new Set([2]))).toEqual({ create: 1, update: 0, unchanged: 0, skip: 4 })
  })

  it('строку без изменений не отметить и не загрузить, она считается отдельно (решение 111)', () => {
    const withSame = [...rows, row(7, 'unchanged', [warn])]
    expect(cleanLines(withSame)).toEqual([2, 3, 6])
    expect(countRows(withSame, new Set([...cleanLines(withSame), 7]))).toEqual({ create: 2, update: 1, unchanged: 1, skip: 2 })
    expect(canCommit(countRows([row(2, 'unchanged')], new Set([2])))).toBe(false)
  })

  it('строка с ошибкой не загружается, даже если её номер попал в набор', () => {
    expect(countRows(rows, new Set([2, 5]))).toEqual({ create: 1, update: 0, unchanged: 0, skip: 4 })
  })

  it('если ничего не отмечено, загружать нечего', () => {
    expect(canCommit(countRows(rows, new Set()))).toBe(false)
    expect(canCommit(countRows(rows, new Set([2])))).toBe(true)
  })

  it('на сервер уходят номера неотмеченных строк', () => {
    expect(excludedLines(rows, new Set(cleanLines(rows)))).toEqual([4, 5])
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

  it('для обновления по ID отправляет только режим и файл (решение 113)', () => {
    const form = uploadBody({ mode: 'update' }, new File(['x'], 'q.zip'))
    expect([...form.keys()]).toEqual(['mode', 'file'])
    expect(form.get('mode')).toBe('update')
  })
})
