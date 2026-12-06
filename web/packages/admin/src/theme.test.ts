import { describe, expect, it } from 'vitest'

import { tokenNames, type Tokens } from '@fs/shared/tokens'

import { themeFromTokens } from './theme'

describe('themeFromTokens', () => {
  it('переносит токены в тему Ant Design', () => {
    const t = Object.fromEntries(tokenNames.map((n) => [n, ''])) as Tokens
    t['color-primary'] = '#123456'
    t['font-size'] = '15px'
    const theme = themeFromTokens(t)
    expect(theme.token?.colorPrimary).toBe('#123456')
    expect(theme.token?.fontSize).toBe(15)
    expect(theme.token?.borderRadius).toBe(6)
  })
})
