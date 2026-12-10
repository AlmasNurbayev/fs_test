// Значение, начинающееся со знака формулы, Excel выполнил бы — перед ним ставится апостроф.
const cell = (v: string) => {
  const safe = /^[=+\-@\t\r]/.test(v) ? `'${v}` : v
  return `"${safe.replaceAll('"', '""')}"`
}

/** CSV для Excel: метка UTF-8, разделитель «;», строки через CRLF. */
export function toCsv(header: string[], rows: string[][]): string {
  return '\uFEFF' + [header, ...rows].map((r) => r.map(cell).join(';')).join('\r\n') + '\r\n'
}

/** Скачивание файла, собранного в браузере: на сервер ничего не уходит. */
export function downloadCsv(name: string, content: string): void {
  const url = URL.createObjectURL(new Blob([content], { type: 'text/csv;charset=utf-8' }))
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  URL.revokeObjectURL(url)
}
