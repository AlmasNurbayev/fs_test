import { useI18n } from '../i18n'
import { Button } from './Button'

/** Серверная пагинация (NFR-P-5): «‹ Страница 2 из 5 › · всего 230». */
export function Pagination({ page, pageSize, total, onChange }: {
  page: number
  pageSize: number
  total: number
  onChange: (page: number) => void
}) {
  const { t } = useI18n()
  const pages = Math.max(1, Math.ceil(total / pageSize))
  return (
    <nav className="ui-pagination" aria-label={t('pagination.label')}>
      <span className="ui-pagination__total">{t('pagination.total', { total })}</span>
      {pages > 1 && (
        <>
          <Button size="sm" isDisabled={page <= 1} onPress={() => onChange(page - 1)} aria-label={t('pagination.prev')}>
            ‹
          </Button>
          <span aria-live="polite">{t('pagination.page', { page, pages })}</span>
          <Button size="sm" isDisabled={page >= pages} onPress={() => onChange(page + 1)} aria-label={t('pagination.next')}>
            ›
          </Button>
        </>
      )}
    </nav>
  )
}
