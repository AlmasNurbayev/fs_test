import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'wouter'

import { api, can, unwrap, type Schemas } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { useMe } from '@shared/session'

import { useI18n } from '../../i18n'
import { Alert } from '../../ui/Card'
import { SearchInput } from '../../ui/inputs'
import { ExportLinks } from './ExportLinks'
import { Rows } from './ProjectReportPage'
import { periodQuery, rowsQuery, type ReportParams } from './reportParams'
import { formatScore } from './resultUtils'
import { PeriodInputs, StatsTable } from './StatsTable'

type QuestionStat = Schemas['QuestionStat']

/**
 * Результаты тестирования — вкладка карточки (FR-RJ-7, решение 117): сводка, таблица
 * тестируемых и аналитика вопросов (FR-RJ-5, только с правом «Аналитика вопросов»).
 */
export function TestResults({ testId, projectId }: { testId: number; projectId: number }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const [params, setParams] = useState<ReportParams>({})
  const apply = (change: Partial<ReportParams>) => setParams((p) => ({ ...p, ...change }))
  const query = { ...periodQuery(params), training_group: params.group || undefined, department: params.department || undefined }
  const summary = useQuery({
    queryKey: ['reports', 'test', testId, query],
    queryFn: () => unwrap(api.GET('/reports/tests/{testId}', { params: { path: { testId }, query } })),
    placeholderData: keepPreviousData,
  })
  const s = summary.data
  return (
    <>
      <div className="fs-filters">
        <PeriodInputs from={params.from ?? ''} to={params.to ?? ''} onChange={apply} />
        <SearchInput label={t('assign.group')} defaultValue="" onSubmit={(group) => apply({ group })} />
        <SearchInput label={t('report.department')} defaultValue="" onSubmit={(department) => apply({ department })} />
        <ExportLinks path={`/reports/tests/${testId}`} query={{ ...query, ...rowsQuery(params), test_id: undefined }} answers={can(me, 'reports.question_stats')} />
      </div>
      {summary.isError && <Alert tone="error" title={errorText(summary.error, tryT)} />}
      {summary.isPending && <p className="ui-muted">{t('common.loading')}</p>}
      {s &&
        (s.stats.assigned === 0 ? (
          <p className="ui-muted">{t('report.noData')}</p>
        ) : (
          <StatsTable
            tests={[{ ...s.stats, test_id: testId, test_name: s.test.name, test_name_kk: s.test.name_kk }]}
            total={s.stats}
          />
        ))}
      {/* key: при смене отбора — первая страница. */}
      <Rows key={JSON.stringify(params)} projectId={projectId} params={params} apply={apply} tests={[]} fixedTest={testId} />
      {can(me, 'reports.question_stats') && <QuestionStats testId={testId} query={query} />}
    </>
  )
}

function QuestionStats({ testId, query }: { testId: number; query: Record<string, string | undefined> }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const stats = useQuery({
    queryKey: ['reports', 'test-questions', testId, query],
    queryFn: () => unwrap(api.GET('/reports/tests/{testId}/questions', { params: { path: { testId }, query } })),
    placeholderData: keepPreviousData,
  })
  const items = stats.data?.items ?? []
  const questions = can(me, 'questions.manage')
  return (
    <section>
      <h3>{t('report.questions')}</h3>
      <p className="ui-muted ui-small">{t('report.questionsHint')}</p>
      {stats.isError && <Alert tone="error" title={errorText(stats.error, tryT)} />}
      {stats.isSuccess && items.length === 0 && <p className="ui-muted">{t('report.noAttempts')}</p>}
      {items.length > 0 && (
        <div className="ui-table-wrap">
          <table className="ui-table">
            <thead>
              <tr>
                <th>{t('report.col.question')}</th>
                <th className="fs-num">{t('report.col.issued')}</th>
                <th className="fs-num">{t('report.col.correct')}</th>
                <th className="fs-num">{t('report.col.partial')}</th>
                <th className="fs-num">{t('report.col.unanswered')}</th>
                <th className="fs-num">{t('report.col.scorePercent')}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((q) => (
                <QuestionRow key={q.question_id} q={q} link={questions} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}

function QuestionRow({ q, link }: { q: QuestionStat; link: boolean }) {
  const { t } = useI18n()
  const text = q.text ?? q.text_kk ?? ''
  const share = (n: number) => (q.answered > 0 ? ` (${formatScore((n * 100) / q.answered)} %)` : '')
  return (
    <tr>
      <td>
        {link ? (
          <Link href={`/questions/${q.question_id}`} className="ui-link">
            {text}
          </Link>
        ) : (
          text
        )}
        <ul className="fs-option-stats">
          {q.options.map((o) => (
            <li key={o.id} className={o.correct ? 'fs-option-stats__correct' : undefined}>
              {o.correct && <span className="visually-hidden">{t('report.correctOption')}: </span>}
              {o.text ?? o.text_kk} — {o.chosen}
              {share(o.chosen)}
            </li>
          ))}
        </ul>
      </td>
      <td className="fs-num">{q.issued}</td>
      <td className="fs-num">{q.correct}</td>
      <td className="fs-num">{q.type === 'multi' ? q.partial : '—'}</td>
      <td className="fs-num">{q.issued - q.answered}</td>
      <td className="fs-num">{q.score_percent === null ? '—' : `${formatScore(q.score_percent)} %`}</td>
    </tr>
  )
}
