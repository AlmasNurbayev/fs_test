import { describe, expect, it } from 'vitest'

import { describeUserAgent, formatDateTime } from './format'

describe('describeUserAgent', () => {
  it.each([
    ['Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36', 'Chrome 140, Windows'],
    ['Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0', 'Edge 140, Windows'],
    ['Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0', 'Firefox 140, Linux'],
    ['Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1', 'Safari 18, iOS'],
    ['Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/139.0.0.0 YaBrowser/25.6.0.0 Mobile Safari/537.36', 'Яндекс Браузер 25, Android'],
    ['curl/8.5.0', 'curl'],
  ])('%s', (ua, want) => {
    expect(describeUserAgent(ua)).toBe(want)
  })

  it('пустой — прочерк', () => {
    expect(describeUserAgent(null)).toBe('—')
  })
})

describe('formatDateTime', () => {
  it('пустое и неверное — прочерк', () => {
    expect(formatDateTime(null)).toBe('—')
    expect(formatDateTime('not a date')).toBe('—')
  })

  it('форматирует дату', () => {
    expect(formatDateTime('2026-12-06T10:00:00Z')).toMatch(/06\.12\.2026/)
  })
})
