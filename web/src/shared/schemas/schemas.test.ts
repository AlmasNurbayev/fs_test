import { describe, expect, it } from 'vitest'

import { changePasswordSchema, clientSchema, emailOrNull, textOrNull, userCreateSchema } from './index'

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
    expect(textOrNull(' ИНН 1 ')).toBe('ИНН 1')
  })
})
