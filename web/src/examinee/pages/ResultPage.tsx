import { useQuery } from '@tanstack/react-query'
import { Link, Redirect } from 'wouter'

import { api, isApiError, unwrap, type AttemptResult, type Me } from '@shared/api'
import { formatDateTime } from '@shared/format'
import { errorText } from '@shared/i18n/errors'
import { Markdown } from '@shared/markdown/Markdown'

import { CertificateLink } from '../components/CertificateLink'
import { Shell } from '../components/Shell'
import { Card, ErrorBox } from '../components/ui'
import { useI18n } from '../i18n'
import { attemptsLeft, useMyAssignments } from '../myAssignments'

/** Результат попытки в объёме, заданном тестированием (FR-AT-8, FR-T-10). */
export function ResultPage({ me, id }: { me: Me; id: number }) {
  const { t, tryT } = useI18n()
  const result = useQuery({
    queryKey: ['attempt', id, 'result'],
    queryFn: () => unwrap(api.GET('/me/attempts/{attemptId}/result', { params: { path: { attemptId: id } } })),
    staleTime: Infinity,
    refetchOnWindowFocus: false,
    retry: false,
  })
  const list = useMyAssignments()
  if (isApiError(result.error, 'attempt_in_progress')) return <Redirect to={`/attempts/${id}`} replace />
  // Ещё одна попытка — если осталась и по этому назначению последняя была эта.
  const again = list.data?.find((a) => a.attempt_id === id && a.state === 'available' && attemptsLeft(a) > 0)
  return (
    <Shell>
      {result.isPending && <p className="ui-muted">{t('common.loading')}</p>}
      {result.isError && <ErrorBox>{errorText(result.error, tryT)}</ErrorBox>}
      {result.data && <Summary r={result.data} />}
      {result.data && me.via_link && <p className="ui-muted ui-small">{t('result.linkNote')}</p>}
      <p className="ui-actions ui-actions--wrap">
        {again && (
          <Link href={`/assignments/${again.id}`} className="ui-button ui-button--primary ui-button--auto">
            {t('result.again')}
          </Link>
        )}
        <Link href="/" className="ui-button ui-button--secondary">
          {t('home.back')}
        </Link>
      </p>
    </Shell>
  )
}

function Summary({ r }: { r: AttemptResult }) {
  const { t, lang } = useI18n()
  const note = r.finish_reason === 'timeout' ? 'result.timeout' : r.finish_reason === 'admin' ? 'result.admin' : null
  // Аннулированный результат — без баллов и причины (FR-AN-5).
  if (r.annulled || r.visibility === 'none' || r.score == null) {
    return (
      <Card>
        <h1 lang={r.lang}>{r.name}</h1>
        <h2>{t(r.annulled ? 'myResults.annulled' : 'result.noneTitle')}</h2>
        {!r.annulled && <p>{t('result.noneText')}</p>}
        {note && <p className="ui-muted">{t(note)}</p>}
      </Card>
    )
  }
  const spent = r.spent_sec ?? 0
  const facts: [string, string][] = [
    [t('result.score'), t('result.scoreOf', { score: r.score, max: r.max_score ?? 0 })],
    [t('result.percent'), `${r.percent} %`],
    [t('instruction.pass'), t(r.pass_mode === 'percent' ? 'instruction.percent' : 'instruction.points', { n: r.pass_score ?? 0 })],
    [t('result.spent'), t('result.spentValue', { min: Math.floor(spent / 60), sec: spent % 60 })],
    [t('result.attempt'), String(r.number)],
    [t('result.finishedAt'), formatDateTime(r.finished_at, lang)],
  ]
  return (
    <>
      <Card>
        <h1 lang={r.lang}>{r.name}</h1>
        <output className={r.passed ? 'ui-verdict ui-verdict--ok' : 'ui-verdict ui-verdict--fail'}>
          {t(r.passed ? 'result.passed' : 'result.failed')}
        </output>
        {note && <p className="ui-muted">{t(note)}</p>}
        {r.certificate && (
          <p>
            <CertificateLink certificate={r.certificate} />
          </p>
        )}
        <dl className="ui-facts">
          {facts.map(([term, value]) => (
            <div key={term}>
              <dt>{term}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
      </Card>
      {r.mistakes && <Review mistakes={r.mistakes} lang={r.lang} />}
    </>
  )
}

/**
 * Разбор — только вопросы с ошибками (FR-T-10). Правильные варианты сервер отдаёт лишь при
 * показе правильных ответов: без них выбор не красится — в вопросе с несколькими ответами
 * среди выбранных может быть и верный, — а у вопроса пишется «Ответ неверный» или «Ответа нет».
 */
function Review({ mistakes, lang }: { mistakes: NonNullable<AttemptResult['mistakes']>; lang: AttemptResult['lang'] }) {
  const { t } = useI18n()
  return (
    <section aria-labelledby="review-title">
      <h2 id="review-title">{t('result.mistakes')}</h2>
      {mistakes.length === 0 && <p>{t('result.noMistakes')}</p>}
      {mistakes.map((m) => (
        <Card key={m.position}>
          <div lang={lang}>
            <h3>{t('result.question', { n: m.position })}</h3>
            <Markdown text={m.text} />
            <p className="ui-review__verdict">{t(m.options.some((o) => o.selected) ? 'result.wrong' : 'result.unanswered')}</p>
            <ul className="ui-review">
              {m.options.map((o) => (
                <li key={o.key} className={optionClass(o)}>
                  <span>{o.text}</span>
                  {o.selected && <em> — {t('result.chosen')}</em>}
                  {o.correct && <em> — {t('result.correct')}</em>}
                </li>
              ))}
            </ul>
            {m.explanation && (
              <>
                <h4>{t('result.explanation')}</h4>
                <Markdown text={m.explanation} />
              </>
            )}
          </div>
          {m.has_images && <p className="ui-muted ui-small">{t('result.hasImage')}</p>}
        </Card>
      ))}
    </section>
  )
}

type ReviewOption = NonNullable<AttemptResult['mistakes']>[number]['options'][number]

function optionClass(o: ReviewOption): string | undefined {
  if (o.correct === undefined || o.correct === null) return o.selected ? 'ui-review__chosen' : undefined
  if (o.correct) return 'ui-review__ok'
  return o.selected ? 'ui-review__wrong' : undefined
}
