import { Link as AriaLink } from 'react-aria-components'

import { useI18n } from '../../i18n'

/**
 * Явный переход к детализации попытки — кнопкой «Открыть» в строке, а не ссылкой на ФИО или
 * процент (этап 8). Подпись для экранного диктора — с сотрудником и номером попытки.
 */
export function OpenAttempt({ id, name, number }: { id: number; name: string; number?: number }) {
  const { t } = useI18n()
  return (
    <AriaLink
      href={`/results/${id}`}
      className="ui-button ui-button--secondary ui-button--sm"
      aria-label={number === undefined ? t('results.openOf', { name }) : t('results.openAttempt', { name, n: number })}
    >
      {t('results.open')}
    </AriaLink>
  )
}
