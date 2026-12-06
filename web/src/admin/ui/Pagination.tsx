import { useId } from 'react'

import { useI18n } from '../i18n'
import { Button } from './Button'

const PAGE_SIZES = [25, 50, 100, 200] as const

/**
 * Серверная пагинация (NFR-P-5): «Всего 230 · по [50] · ‹ Страница 2 из 5 ›».
 * Кнопки видны всегда; выбор размера страницы — если передан onPageSizeChange.
 */
export function Pagination({ page, pageSize, total, onChange, onPageSizeChange }: {
  page: number
  pageSize: number
  total: number
  onChange: (page: number) => void
  onPageSizeChange?: (size: number) => void
}) {
  const { t } = useI18n()
  const sizeId = useId()
  const pages = Math.max(1, Math.ceil(total / pageSize))
  return (
    <nav className="ui-pagination" aria-label={t('pagination.label')}>
      <span className="ui-pagination__total">{t('pagination.total', { total })}</span>
      {onPageSizeChange && (
        <span className="ui-pagination__size">
          <label htmlFor={sizeId}>{t('pagination.pageSize')}</label>
          <select id={sizeId} className="ui-native-select" value={pageSize} onChange={(e) => onPageSizeChange(Number(e.target.value))}>
            {PAGE_SIZES.map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        </span>
      )}
      <Button size="sm" isDisabled={page <= 1} onPress={() => onChange(page - 1)} aria-label={t('pagination.prev')}>
        ‹
      </Button>
      <span aria-live="polite">{t('pagination.page', { page, pages })}</span>
      <Button size="sm" isDisabled={page >= pages} onPress={() => onChange(page + 1)} aria-label={t('pagination.next')}>
        ›
      </Button>
    </nav>
  )
}
