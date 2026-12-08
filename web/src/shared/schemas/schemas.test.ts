import { describe, expect, it } from 'vitest'

import {
  changePasswordSchema,
  clientSchema,
  emailOrNull,
  examineeGenerateSchema,
  parsePeople,
  projectSchema,
  textOrNull,
  userCreateSchema,
  versionSchema,
} from './index'

describe('changePasswordSchema', () => {
  it('новый пароль и повтор должны совпадать', () => {
    const r = changePasswordSchema.safeParse({ current_password: 'old', new_password: 'new-password-1', confirm: 'other' })
    expect(r.success).toBe(false)
    expect(r.error?.issues[0]).toMatchObject({ path: ['confirm'], message: 'field.mismatch' })
  })

  it('новый пароль не должен совпадать с текущим', () => {
    const r = changePasswordSchema.safeParse({ current_password: 'same', new_password: 'same', confirm: 'same' })
    expect(r.error?.issues[0]).toMatchObject({ path: ['new_password'], message: 'field.same_password' })
  })
})

describe('userCreateSchema', () => {
  const base = { login: 'ivanov', full_name: 'Иванов Иван', email: '', roles: ['manager'], password: '' }

  it('принимает сотрудника без e-mail и пароля', () => {
    expect(userCreateSchema.safeParse(base).success).toBe(true)
  })

  it.each([['ив'], ['иванов'], ['a b c']])('отклоняет логин %s', (login) => {
    const r = userCreateSchema.safeParse({ ...base, login })
    expect(r.error?.issues[0]?.message).toBe('field.login_format')
  })

  it('проверяет e-mail и роли', () => {
    const r = userCreateSchema.safeParse({ ...base, email: 'нет', roles: [] })
    expect(r.error?.issues.map((i) => i.message).sort()).toEqual(['field.email', 'field.required'])
  })

  it('пустой e-mail — null', () => {
    expect(emailOrNull('  ')).toBeNull()
    expect(emailOrNull(' a@b.kz ')).toBe('a@b.kz')
  })
})

// FR-CL-1: обязательны код и название, остальные поля — по ограничениям API.
describe('clientSchema', () => {
  const base = { code: 'alpha', name: 'Альфа', inn: '', contact_name: '', email: '', phone: '', note: '', is_active: true }

  it('принимает клиента только с кодом и названием', () => {
    expect(clientSchema.safeParse(base).success).toBe(true)
  })

  it('проверяет обязательные поля, e-mail и длину', () => {
    const r = clientSchema.safeParse({ ...base, code: '  ', email: 'нет', phone: '1'.repeat(51) })
    expect(r.error?.issues.map((i) => i.message).sort()).toEqual(['field.email', 'field.required', 'field.too_long'])
  })

  it('пустая строка — null', () => {
    expect(textOrNull(' ')).toBeNull()
    expect(textOrNull(' БИН 1 ')).toBe('БИН 1')
  })
})

// FR-CL-7, решение 70: список сотрудников — ФИО и необязательный табельный номер.
describe('parsePeople', () => {
  it('разбирает ФИО и номер через табуляцию или «;», пропускает пустые строки', () => {
    expect(parsePeople(' Иванов Иван \n\nПетров Пётр\t 007 \nСидоров; 12\nОрлов Олег\t')).toEqual([
      { full_name: 'Иванов Иван', personnel_no: null },
      { full_name: 'Петров Пётр', personnel_no: '007' },
      { full_name: 'Сидоров', personnel_no: '12' },
      { full_name: 'Орлов Олег', personnel_no: null },
    ])
  })

  it('строка без ФИО и длинный номер — ошибки формы', () => {
    const base = { position: '', department: '' }
    expect(examineeGenerateSchema.safeParse({ ...base, people: 'Иванов\t1' }).success).toBe(true)
    expect(examineeGenerateSchema.safeParse({ ...base, people: '\t007' }).error?.issues[0]?.message).toBe('field.people_line')
    expect(examineeGenerateSchema.safeParse({ ...base, people: 'Иванов\t' + '1'.repeat(51) }).error?.issues[0]?.message).toBe(
      'field.personnel_no_long',
    )
  })
})

describe('projectSchema', () => {
  it('название обязательно, пробелы обрезаются; кода у проекта нет (FR-PT-1)', () => {
    expect(projectSchema.safeParse({ name: ' ', description: '', is_active: true }).success).toBe(false)
    const r = projectSchema.safeParse({ name: ' Миграция ', description: '', is_active: true })
    expect(r.data).toEqual({ name: 'Миграция', description: '', is_active: true })
  })
})

describe('versionSchema', () => {
  it('номера — целые от 0 до 9999, релиз можно не указывать (решение 71)', () => {
    expect(versionSchema.safeParse({ major: '3', minor: '1', release: '' }).success).toBe(true)
    expect(versionSchema.safeParse({ major: '3', minor: '1', release: '25' }).success).toBe(true)
    expect(versionSchema.safeParse({ major: '', minor: '1', release: '' }).success).toBe(false)
    expect(versionSchema.safeParse({ major: '3', minor: '1.5', release: '' }).success).toBe(false)
    const r = versionSchema.safeParse({ major: '3', minor: '10000', release: '' })
    expect(r.error?.issues[0]).toMatchObject({ path: ['minor'], message: 'field.version_number' })
  })
})
