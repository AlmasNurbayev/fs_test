import { Link } from 'wouter'

import type { MyAssignment } from '@shared/api'

import { useI18n } from '../i18n'

type Brief = NonNullable<MyAssignment['result']>

/**
 * Итог последней завершённой попытки на карточке (решение 120): баллы, процент и «пройдено» —
 * в объёме настройки тестирования (FR-T-10), у аннулированной — только пометка (FR-AN-5).
 * Ссылка ведёт на разбор ошибок, только если он разрешён и ошибки есть: разбор показывает только
 * их, а итог виден и так.
 */
export function ResultLine({ item: a }: { item: MyAssignment }) {
  const { t } = useI18n()
  const r: Brief | null = a.result
  if (!r) return null
  const previous = a.state === 'available' || a.state === 'upcoming'
  let text: string
  if (r.annulled) text = t('myResults.annulled')
  else if (r.percent === null) text = t('result.noneText')
  else
    text = t('card.result', {
      score: r.score ?? 0,
      max: r.max_score ?? 0,
      percent: r.percent,
      verdict: t(r.passed ? 'myResults.passed' : 'myResults.failed'),
    })
  return (
    <>
      <p className={r.annulled ? 'ui-annulled' : r.passed === false ? 'ui-result-line ui-result-line--failed' : 'ui-result-line'}>
        {previous && `${t('card.previous')}. `}
        {text}
      </p>
      {r.review && a.attempt_id != null && r.score !== r.max_score && (
        <p>
          <Link href={`/attempts/${a.attempt_id}/result`} className="ui-link">
            {t('result.mistakes')}
          </Link>
        </p>
      )}
    </>
  )
}
