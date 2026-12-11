/**
 * Значок файла выгрузки: лист с загнутым углом и цветной плашкой «PDF» или «XLS».
 * Декоративный (aria-hidden): доступное имя даёт ссылка или кнопка, в которой он стоит.
 */
export function FileIcon({ kind, size = 24 }: { kind: 'pdf' | 'xlsx'; size?: number }) {
  const pdf = kind === 'pdf'
  return (
    <svg viewBox="0 0 24 24" width={size} height={size} aria-hidden="true" focusable="false" className="fs-file-icon">
      <path d="M6 2.5h8.5L19 7v14.5H6z" fill="#fff" stroke="currentColor" strokeWidth="1.2" strokeLinejoin="round" />
      <path d="M14.5 2.5V7H19" fill="none" stroke="currentColor" strokeWidth="1.2" strokeLinejoin="round" />
      <rect x="2" y="11.5" width="16" height="8" rx="1.5" fill={pdf ? '#c62828' : '#1d6f42'} />
      <text x="10" y="17.6" textAnchor="middle" fontSize="6.2" fontWeight="700" fontFamily="system-ui, sans-serif" fill="#fff">
        {pdf ? 'PDF' : 'XLS'}
      </text>
    </svg>
  )
}
