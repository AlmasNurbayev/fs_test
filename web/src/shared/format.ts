// Форматирование для интерфейса. Время в API — UTC (ISO 8601), показывается в поясе браузера.

const locales = { ru: 'ru-RU', kk: 'kk-KZ' } as const

export function formatDateTime(iso: string | null | undefined, lang: 'ru' | 'kk' = 'ru'): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return new Intl.DateTimeFormat(locales[lang], { dateStyle: 'short', timeStyle: 'short' }).format(d)
}

/** Срок в поясе назначения (FR-AS-2); незнакомый браузеру пояс — в своём. */
export function formatInZone(iso: string, timeZone: string, lang: 'ru' | 'kk' = 'ru'): string {
  try {
    return new Intl.DateTimeFormat(locales[lang], { dateStyle: 'short', timeStyle: 'short', timeZone }).format(new Date(iso))
  } catch {
    return formatDateTime(iso, lang)
  }
}

/** Дата момента времени (ISO 8601) без часов — в поясе браузера, например дата выдачи сертификата. */
export function formatDay(iso: string | null | undefined, lang: 'ru' | 'kk' = 'ru'): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return new Intl.DateTimeFormat(locales[lang], { dateStyle: 'short' }).format(d)
}

/** Дата без времени «ГГГГ-ММ-ДД» → «ДД.ММ.ГГГГ»; часовой пояс не влияет. */
export function formatDate(date: string | null | undefined): string {
  const m = date ? /^(\d{4})-(\d{2})-(\d{2})$/.exec(date) : null
  return m ? `${m[3]}.${m[2]}.${m[1]}` : '—'
}

/** Браузер и ОС из User-Agent (FR-AU-7) — для списка сессий, без внешних библиотек. */
export function describeUserAgent(ua: string | null | undefined): string {
  if (!ua) return '—'
  const browser =
    match(ua, /Edg(?:e|A|iOS)?\/(\d+)/, 'Edge') ??
    match(ua, /YaBrowser\/(\d+)/, 'Яндекс Браузер') ??
    match(ua, /OPR\/(\d+)/, 'Opera') ??
    match(ua, /Firefox\/(\d+)/, 'Firefox') ??
    match(ua, /Chrome\/(\d+)/, 'Chrome') ??
    match(ua, /Version\/(\d+)[^ ]* (?:Mobile\/\S+ )?Safari\//, 'Safari') ??
    (/curl\//.test(ua) ? 'curl' : null)
  const os = /Windows/.test(ua)
    ? 'Windows'
    : /Android/.test(ua)
      ? 'Android'
      : /iPhone|iPad|iPod/.test(ua)
        ? 'iOS'
        : /Mac OS X|Macintosh/.test(ua)
          ? 'macOS'
          : /Linux/.test(ua)
            ? 'Linux'
            : null
  const parts = [browser, os].filter(Boolean)
  return parts.length ? parts.join(', ') : ua.slice(0, 60)
}

function match(ua: string, re: RegExp, name: string): string | null {
  const m = re.exec(ua)
  return m ? `${name} ${m[1]}` : null
}
