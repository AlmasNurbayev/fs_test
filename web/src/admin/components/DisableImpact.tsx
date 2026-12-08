// Предупреждение перед отключением вопросов: каким опубликованным тестированиям перестанет
// хватать (FR-Q-10). Считает сервер; это предупреждение, отключить всё равно можно.
import { useQuery } from '@tanstack/react-query'
import { Link } from 'wouter'

import type { DisableImpact } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../i18n'
import { Loading } from '../ui/Button'
import { Alert } from '../ui/Card'
import { fetchImpact, hasImpact } from './impactApi'

export function ImpactAlert({ impact }: { impact: DisableImpact }) {
  const { t } = useI18n()
  if (!hasImpact(impact)) return null
  return (
    <Alert tone="warning" title={t('impact.title')}>
      <ul className="fs-answers">
        {impact.tests.map((x) => (
          <li key={x.id}>
            <Link href={`/tests/${x.id}`} className="ui-link">
              {x.name ?? x.name_kk}
            </Link>{' '}
            ({x.client_name}, {x.project_name}) — {x.languages.map((l) => t(l === 'ru' ? 'test.langRu' : 'test.langKk')).join(', ')}
          </li>
        ))}
      </ul>
      {impact.other_tests > 0 && <p>{t('impact.other', { n: impact.other_tests })}</p>}
    </Alert>
  )
}

/** То же с загрузкой: показывается рядом с переключателем или в окне подтверждения. */
export function DisableWarning({ questionIds, clientId }: { questionIds: number[]; clientId?: number }) {
  const { t, tryT } = useI18n()
  const impact = useQuery({
    queryKey: ['tests', 'impact', clientId ?? null, questionIds],
    queryFn: () => fetchImpact(questionIds, clientId),
    enabled: questionIds.length > 0,
    staleTime: 0,
  })
  if (impact.isLoading) return <Loading label={t('common.loading')} />
  if (impact.isError) return <Alert tone="error" title={errorText(impact.error, tryT)} />
  return impact.data ? <ImpactAlert impact={impact.data} /> : null
}
