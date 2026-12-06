// @vitest-environment node
import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

import { px, tokenNames } from './index'

describe('токены', () => {
  it('каждое имя из tokenNames объявлено в tokens.css и наоборот', () => {
    const css = readFileSync(new URL('./tokens.css', import.meta.url), 'utf8')
    const declared = [...css.matchAll(/--fs-([a-z0-9-]+)\s*:/g)].map((m) => m[1]).sort()
    expect(declared).toEqual([...tokenNames].sort())
  })

  it('px', () => {
    expect(px('14px', 1)).toBe(14)
    expect(px('', 7)).toBe(7)
  })
})
