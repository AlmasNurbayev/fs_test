import { describe, expect, it } from 'vitest'

import { toCsv } from './csv'

describe('toCsv', () => {
  it('метка UTF-8, «;», кавычки и защита от формул Excel', () => {
    expect(toCsv(['ФИО', 'Пароль'], [['Иванов "Ваня"', '=1+2']])).toBe(
      '\uFEFF"ФИО";"Пароль"\r\n"Иванов ""Ваня""";"\'=1+2"\r\n',
    )
  })
})
