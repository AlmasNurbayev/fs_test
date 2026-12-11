import { useQuery } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { Link } from 'wouter'

import { api, can, unwrap } from '@shared/api'
import { FileIcon } from '@shared/FileIcon'
import { describeUserAgent, formatDate, formatDateTime } from '@shared/format'
import { errorText } from '@shared/i18n/errors'
import { Markdown } from '@shared/markdown/Markdown'
import { useMe } from '@shared/session'

import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Card, Result, Tag } from '../../ui/Card'
import { Tabs } from '../../ui/Tabs'
import { ImageList } from '../questions/images'
import { AnnulDialog } from './AnnulDialog'
import { ExportLinks } from './ExportLinks'
import { VerdictTag } from './marks'
import {
  certificateHref,
  formatDuration,
  formatScore,
  hasOtherLang,
  inLang,
  resultsHref,
  type AttemptReview,
  type ReviewQuestion,
} from './resultUtils'

type Lang = 'ru' | 'kk'

/**
 * Детализация попытки (FR-RP-3): шапка с итогом и аннулированием (FR-AN-4), вопросы в порядке
 * выдачи с выбором тестируемого и баллами — на языке попытки с переключением на другой
 * (FR-LANG-7); правильные ответы — по праву (решение 85). Журнал событий — отдельной вкладкой
 * (FR-AC-9). Аннулирование и его отмена с причиной и историей — по праву (FR-AN-1, FR-AN-2).
 */
export default function AttemptPage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const review = useQuery({
    queryKey: ['attempts', id],
    queryFn: () => unwrap(api.GET('/attempts/{attemptId}', { params: { path: { attemptId: id } } })),
  })
  const back = (
    <Link href={resultsHref(review.data ? { assignment: review.data.assignment_id } : {})} className="ui-link">
      {t('results.toList')}
    </Link>
  )
  if (review.isLoading) return <Loading label={t('common.loading')} />
  if (review.isError || !review.data) return <Result title={errorText(review.error, tryT)} actions={back} />
  const a = review.data
  const questions = <Questions attempt={a} />
  return (
    <Card
      title={t('results.attemptTitle', { n: a.number, name: a.full_name })}
      extra={
        <span className="fs-export">
          <ExportLinks path={`/attempts/${a.id}`} answers />
          {back}
        </span>
      }
    >
      <Header attempt={a} />
      {a.certificate && <Certificate certificate={a.certificate} download={can(me, 'reports.certificate')} />}
      {can(me, 'attempts.annul') && <Annulment attempt={a} />}
      {can(me, 'reports.attempt_events') ? (
        <Tabs
          label={t('results.tabs')}
          items={[
            { id: 'questions', title: t('results.tabQuestions'), content: questions },
            { id: 'events', title: t('results.tabEvents'), content: <Events id={a.id} /> },
          ]}
        />
      ) : (
        questions
      )}
    </Card>
  )
}

function Header({ attempt: a }: { attempt: AttemptReview }) {
  const { t } = useI18n()
  const me = useMe().data
  const person = can(me, 'clients.manage') ? (
    <Link href={`/examinees/${a.examinee_id}`} className="ui-link">
      {a.full_name}
    </Link>
  ) : (
    a.full_name
  )
  const rows: [string, ReactNode][] = [
    [t('results.col.person'), <>{person} <span className="ui-muted">{a.login}</span></>],
    [t('results.job'), [a.position, a.department].filter(Boolean).join(' · ') || '—'],
    [t('results.col.test'), a.test_name ?? a.test_name_kk],
    [t('results.where'), [a.client_name, a.project_name].join(' · ')],
    [t('assign.group'), a.training_group ?? '—'],
    [t('results.lang'), t(`lang.${a.lang}`)],
    [t('results.col.started'), formatDateTime(a.started_at)],
    [
      t('results.finished'),
      a.finished_at ? `${formatDateTime(a.finished_at)} · ${t(`results.reason.${a.finish_reason ?? 'user'}`)}` : t('results.status.in_progress'),
    ],
    [t('results.col.spent'), formatDuration(a.spent_sec)],
    [
      t('results.col.result'),
      <>
        {a.status === 'finished' && (
          <>{t('results.score', { score: formatScore(a.score), max: formatScore(a.max_score), percent: formatScore(a.percent) })} </>
        )}
        <VerdictTag attempt={a} />
        <div className="ui-muted">
          {t(a.pass_mode === 'percent' ? 'results.passPercent' : 'results.passPoints', { n: formatScore(a.pass_score) })}
        </div>
      </>,
    ],
  ]
  return (
    <>
      {a.annulment && (
        <Alert tone="warning" title={t('results.annulledAt', { at: formatDateTime(a.annulment.at) })}>
          {t('results.annulledHint', { by: a.annulment.by ?? '—', reason: a.annulment.reason })}
        </Alert>
      )}
      <dl className={a.annulment ? 'fs-details fs-annulled' : 'fs-details'}>
        {rows.map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
    </>
  )
}

/** Кнопка аннулирования или его отмены и история (FR-AN-1, FR-AN-2). */
/** Сертификат попытки (FR-RE-6): номер, дата выдачи, недействителен ли; скачать — по праву. */
function Certificate({ certificate: c, download }: { certificate: NonNullable<AttemptReview['certificate']>; download: boolean }) {
  const { t } = useI18n()
  const label = t('certificates.download', { number: c.number })
  return (
    <div className="fs-section">
      <h3 className="fs-subtitle">{t('certificate.title')}</h3>
      <p className="fs-row-actions">
        <span>{t('certificate.number', { number: c.number, at: formatDate(c.issued_at) })}</span>
        {c.revoked_at && <Tag tone="error">{t('certificate.revoked')}</Tag>}
        {download && (
          <a className="ui-button ui-button--secondary fs-file-button" href={certificateHref(c.id)} download aria-label={label} title={label}>
            <FileIcon kind="pdf" />
          </a>
        )}
      </p>
      {c.revoked_at && <p className="ui-muted">{t('certificate.restoreNote')}</p>}
    </div>
  )
}

function Annulment({ attempt: a }: { attempt: AttemptReview }) {
  const { t } = useI18n()
  const [open, setOpen] = useState(false)
  if (a.status !== 'finished') return null
  const restore = a.annulment !== null
  return (
    <div className="fs-section">
      <p className="fs-row-actions">
        <Button variant={restore ? 'secondary' : 'danger'} size="sm" onPress={() => setOpen(true)}>
          {restore ? t('annul.restore') : t('annul.submit')}
        </Button>
      </p>
      {open && <AnnulDialog ids={[a.id]} restore={restore} onClose={() => setOpen(false)} />}
      {a.annulments.length > 0 && (
        <>
          <h3 className="fs-subtitle">{t('annul.history')}</h3>
          <ul className="fs-answers">
            {a.annulments.map((h) => (
              <li key={`${h.at}-${h.action}`}>
                {t(`annul.entry.${h.action}`, { at: formatDateTime(h.at), by: h.by, reason: h.reason })}
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  )
}

function Questions({ attempt: a }: { attempt: AttemptReview }) {
  const { t } = useI18n()
  const [lang, setLang] = useState<Lang>(a.lang)
  const other: Lang = a.lang === 'ru' ? 'kk' : 'ru'
  return (
    <div className="fs-section">
      {hasOtherLang(a.questions, a.lang) && (
        <p className="fs-row-actions">
          <span>{t('results.showIn')}</span>
          {([a.lang, other] as const).map((l) => (
            <Button key={l} size="sm" variant={lang === l ? 'primary' : 'secondary'} onPress={() => setLang(l)}>
              {l === a.lang ? t('results.langOfAttempt', { lang: t(`lang.${l}`) }) : t(`lang.${l}`)}
            </Button>
          ))}
        </p>
      )}
      {!a.show_correct && <p className="ui-muted">{t('results.noCorrect')}</p>}
      <ol className="fs-review">
        {a.questions.map((q) => (
          <QuestionItem key={q.position} question={q} lang={lang} showCorrect={a.show_correct} finished={a.status === 'finished'} />
        ))}
      </ol>
    </div>
  )
}

function QuestionItem({ question: q, lang, showCorrect, finished }: { question: ReviewQuestion; lang: Lang; showCorrect: boolean; finished: boolean }) {
  const { t } = useI18n()
  const text = inLang(q.text, q.text_kk, lang)
  const explanation = q.explanation !== null || q.explanation_kk !== null ? inLang(q.explanation, q.explanation_kk, lang) : null
  const full = q.score !== null && q.score >= q.weight
  return (
    <li className="fs-review__item" lang={lang}>
      <div className="fs-review__head">
        <strong>{t('results.question', { n: q.position })}</strong>
        <Tag tone={q.status === 'answered' ? undefined : 'warning'}>{t(`results.qstatus.${q.status}`)}</Tag>
        {finished && (
          <Tag tone={full ? 'success' : 'error'}>{t('results.points', { score: formatScore(q.score), weight: formatScore(q.weight) })}</Tag>
        )}
        {q.flagged && <Tag>{t('results.flagged')}</Tag>}
        <Link href={`/questions/${q.question_id}`} className="ui-link ui-muted">
          {t('results.inBank', { id: q.question_id })}
        </Link>
      </div>
      {text.fallback && <p className="ui-muted">{t('results.noTranslation')}</p>}
      <Markdown text={text.text} />
      {q.image_ids.length > 0 && <ImageList ids={q.image_ids} />}
      <ul className="fs-review__options">
        {q.options.map((o) => {
          const option = inLang(o.text, o.text_kk, lang)
          const cls = o.correct ? 'fs-review__ok' : o.selected ? 'fs-review__wrong' : undefined
          return (
            <li key={o.key} className={cls}>
              <span>{option.text}</span>
              {o.selected && <em> — {t('results.chosen')}</em>}
              {o.correct && <em> — {t('results.correct')}</em>}
            </li>
          )
        })}
      </ul>
      {showCorrect && explanation && (
        <div className="fs-review__explanation">
          <span className="ui-muted">{t('results.explanation')}</span>
          <Markdown text={explanation.text} />
        </div>
      )}
    </li>
  )
}

function Events({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const events = useQuery({
    queryKey: ['attempts', id, 'events'],
    queryFn: () => unwrap(api.GET('/attempts/{attemptId}/events', { params: { path: { attemptId: id } } })),
  })
  if (events.isLoading) return <Loading label={t('common.loading')} />
  if (events.isError || !events.data) return <Alert tone="error" title={errorText(events.error, tryT)} />
  return (
    <div className="fs-section">
      <p className="ui-muted">{t('results.eventsHint')}</p>
      <div className="ui-table-wrap">
        <table className="ui-table">
          <thead>
            <tr>
              <th>{t('results.event.at')}</th>
              <th>{t('results.event.type')}</th>
              <th>{t('results.event.position')}</th>
              <th>{t('results.event.data')}</th>
              <th>{t('results.event.where')}</th>
            </tr>
          </thead>
          <tbody>
            {events.data.items.map((e) => (
              <tr key={e.id}>
                <td className="fs-nowrap">{formatDateTime(e.at)}</td>
                <td>{tryT(`results.event.${e.type}`) ?? e.type}</td>
                <td>{e.position ?? '—'}</td>
                <td className="fs-mono">
                  {Object.keys(e.payload).length > 0 ? JSON.stringify(e.payload) : '—'}
                  {e.seq !== null && <span className="ui-muted"> · seq {e.seq}</span>}
                </td>
                <td>
                  {e.ip ?? '—'}
                  <div className="ui-muted">{describeUserAgent(e.user_agent)}</div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}
