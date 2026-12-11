import { useQuery } from '@tanstack/react-query'
import { Link } from 'wouter'

import { api, unwrap, type Schemas } from '@shared/api'
import { formatDateTime } from '@shared/format'
import { FileIcon } from '@shared/FileIcon'
import { errorText } from '@shared/i18n/errors'

import { CertificateLink } from '../components/CertificateLink'
import { Shell } from '../components/Shell'
import { Card, ErrorBox } from '../components/ui'
import { useI18n } from '../i18n'
import { localized } from '../myAssignments'

type MyResult = Schemas['MyResult']

/**
 * Свой персональный отчёт (FR-RP-4): все свои попытки; баллы и итог — только если их
 * показывает настройка тестирования (FR-T-10), у аннулированной — только статус (FR-AN-5).
 */
export function MyResultsPage() {
  const { t, tryT } = useI18n()
  const list = useQuery({
    queryKey: ['me', 'results'],
    queryFn: () => unwrap(api.GET('/me/results')),
  })
  const items = list.data?.items ?? []
  return (
    <Shell>
      <h1>{t('myResults.title')}</h1>
      {list.isPending && <p className="ui-muted">{t('common.loading')}</p>}
      {list.isError && <ErrorBox>{errorText(list.error, tryT)}</ErrorBox>}
      {list.isSuccess && items.length === 0 && <p className="ui-muted">{t('myResults.empty')}</p>}
      {items.map((r) => (
        <Item key={r.attempt_id} r={r} />
      ))}
      <p className="ui-actions ui-actions--wrap">
        <Link href="/" className="ui-button ui-button--secondary">
          {t('home.back')}
        </Link>
        {/* Свой отчёт в PDF (FR-RP-4): тексты отчётов — на русском (FR-LANG-9). */}
        {items.length > 0 && (
          <a
            href="/api/v1/me/results/export"
            className="ui-button ui-button--secondary fs-file-button"
            download
            aria-label={t('myResults.pdf')}
            title={t('myResults.pdf')}
          >
            <FileIcon kind="pdf" />
          </a>
        )}
      </p>
    </Shell>
  )
}

function Item({ r }: { r: MyResult }) {
  const { t, lang } = useI18n()
  const finished = r.status === 'finished'
  let outcome: string
  if (r.annulled) outcome = t('myResults.annulled')
  else if (!finished) outcome = t('myResults.inProgress')
  else if (r.percent === null) outcome = t('result.noneText')
  else
    outcome = `${t('result.scoreOf', { score: r.score ?? 0, max: r.max_score ?? 0 })} · ${r.percent} % · ${t(r.passed ? 'myResults.passed' : 'myResults.failed')}`
  // Разбор открывается, если он есть и результат не аннулирован.
  const review = finished && !r.annulled && (r.visibility === 'review' || r.visibility === 'review_with_answers')
  return (
    <Card>
      <div className="ui-card__head">
        <div>
          <h3>{localized(r.name, r.name_kk, lang)}</h3>
          <p className="ui-muted ui-small">
            {t('result.attempt')}: {r.number} · {formatDateTime(r.finished_at ?? r.started_at, lang)}
          </p>
          <p className={r.annulled ? 'ui-annulled' : undefined}>{outcome}</p>
        </div>
        {review && (
          <Link href={`/attempts/${r.attempt_id}/result`} className="ui-button ui-button--secondary">
            {t('instruction.result')}
          </Link>
        )}
        {r.certificate && <CertificateLink certificate={r.certificate} />}
      </div>
    </Card>
  )
}
