import { formatDateTime } from '@shared/format'

import { useI18n } from '../../i18n'
import { Tag } from '../../ui/Card'
import { verdict, type AttemptRow } from './resultUtils'

/** Итог попытки: идёт, сдал, не сдал. */
export function VerdictTag({ attempt }: { attempt: Pick<AttemptRow, 'status' | 'passed'> }) {
  const { t } = useI18n()
  const v = verdict(attempt)
  const tone = v === 'passed' ? 'success' : v === 'failed' ? 'error' : 'accent'
  return <Tag tone={tone}>{t(`results.verdict.${v}`)}</Tag>
}

/**
 * Метка «Аннулирован» с датой (FR-AN-4): текстом, а не только цветом; причина и кто
 * аннулировал — во всплывающей подсказке.
 */
export function AnnulledMark({ annulment }: { annulment: NonNullable<AttemptRow['annulment']> }) {
  const { t } = useI18n()
  const hint = t('results.annulledHint', { by: annulment.by ?? '—', reason: annulment.reason })
  return (
    <span className="fs-annulled-mark" title={hint}>
      {t('results.annulledAt', { at: formatDateTime(annulment.at) })}
    </span>
  )
}
