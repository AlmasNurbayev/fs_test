import { afterEach, describe, expect, it, vi } from 'vitest'

import { clockFrom, formatRemaining } from './clock'

describe('часы попытки', () => {
  afterEach(() => vi.useRealTimers())

  it('расхождение часов берётся из server_now (FR-AC-3)', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-09T10:00:00Z'))
    // Часы браузера отстают от сервера на минуту.
    const c = clockFrom({ deadline_at: '2026-12-09T10:31:00Z', server_now: '2026-12-09T10:01:00Z' })
    expect(c.offset).toBe(60_000)
    expect(Date.parse(c.deadline) - (Date.now() + c.offset)).toBe(30 * 60_000)
  })

  it('форматирует остаток', () => {
    expect(formatRemaining(0)).toEqual({ days: 0, clock: '00:00' })
    expect(formatRemaining(-5000).clock).toBe('00:00')
    expect(formatRemaining(61_000).clock).toBe('01:01')
    expect(formatRemaining(3_725_000).clock).toBe('1:02:05')
    expect(formatRemaining(2 * 86_400_000 + 3_600_000)).toEqual({ days: 2, clock: '1:00:00' })
  })
})
