import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Link, useLocation, useSearch } from 'wouter'

import { api, can, unwrap } from '@shared/api'
import { formatDateTime } from '@shared/format'
import { errorText } from '@shared/i18n/errors'
import { useMe } from '@shared/session'

import { useI18n } from '../../i18n'
import { Loading } from '../../ui/Button'
import { Alert, Card, Result, Tag } from '../../ui/Card'
import { Select } from '../../ui/inputs'
import { statusTone } from '../assignments/assignmentUtils'
import { ExportLinks } from './ExportLinks'
import { AnnulledMark, VerdictTag } from './marks'
import { idParam, periodQuery, readParams, writeParams, type ReportParams } from './reportParams'
import { formatDuration, formatScore } from './resultUtils'
import { PeriodInputs } from './StatsTable'

const PARAMS = ['project', 'from', 'to'] as const

/**
 * Персональный отчёт (FR-RP-1): назначения сотрудника за период по проекту или по всем
 * проектам со всеми попытками; аннулированные — серой строкой с меткой (FR-AN-4).
 */
export default function PersonalReportPage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const [, navigate] = useLocation()
  const params = readParams(useSearch(), PARAMS)
  const apply = (change: Partial<ReportParams>) => navigate(writeParams(`/reports/examinees/${id}`, { ...params, ...change }), { replace: true })
  const query = { ...periodQuery(params), project_id: idParam(params.project) }
  const report = useQuery({
    queryKey: ['reports', 'personal', id, query],
    queryFn: () => unwrap(api.GET('/reports/examinees/{examineeId}', { params: { path: { examineeId: id }, query } })),
    placeholderData: keepPreviousData,
  })
  const clientId = report.data?.examinee.client_id
  const projects = useQuery({
    queryKey: ['projects', { client: clientId, all: true }],
    queryFn: () => unwrap(api.GET('/projects', { params: { query: { client_id: clientId, limit: 200 } } })),
    enabled: clientId !== undefined,
  })
  if (report.isLoading) return <Loading label={t('common.loading')} />
  if (!report.data) return <Result title={errorText(report.error, tryT)} />
  const { examinee: x, items } = report.data
  const details = can(me, 'reports.attempt_details')
  return (
    <Card title={t('report.personalTitle', { name: x.full_name })} extra={<ExportLinks path={`/reports/examinees/${id}`} query={query} />}>
      <dl className="fs-details">
        <dt>{t('examinee.login')}</dt>
        <dd>{x.login}</dd>
        <dt>{t('report.client')}</dt>
        <dd>
          <Link href={`/clients/${x.client_id}`} className="ui-link">
            {x.client_name}
          </Link>
        </dd>
        {x.personnel_no && (
          <>
            <dt>{t('examinee.personnelNoShort')}</dt>
            <dd>{x.personnel_no}</dd>
          </>
        )}
        <dt>{t('examinee.position')}</dt>
        <dd>{[x.position, x.department].filter(Boolean).join(', ') || '—'}</dd>
      </dl>
      <div className="fs-filters">
        <Select<string>
          label={t('results.project')}
          allLabel={t('common.all')}
          value={params.project || undefined}
          onChange={(project) => apply({ project: project ?? '' })}
          options={(projects.data?.items ?? []).map((p) => ({ value: String(p.id), label: p.name }))}
        />
        <PeriodInputs from={params.from ?? ''} to={params.to ?? ''} onChange={apply} />
      </div>
      {report.isError && <Alert tone="error" title={errorText(report.error, tryT)} />}
      {items.length === 0 && <p className="ui-muted">{t('report.noData')}</p>}
      {items.map((a) => (
        <section key={a.id} className="fs-personal-item">
          <h3>
            {a.test_name ?? a.test_name_kk} <Tag tone={statusTone(a.status)}>{t(`assignments.status.${a.status}`)}</Tag>
          </h3>
          <p className="ui-muted">
            {[a.project_name, a.training_group, t('report.assignedAt', { at: formatDateTime(a.created_at) }), t('report.attemptsOf', { used: a.attempts_used, total: a.attempts_total })]
              .filter(Boolean)
              .join(' · ')}
          </p>
          {a.attempts.length > 0 && (
            <div className="ui-table-wrap">
              <table className="ui-table">
                <thead>
                  <tr>
                    <th>{t('report.col.attempt')}</th>
                    <th>{t('results.col.started')}</th>
                    <th>{t('results.col.spent')}</th>
                    <th>{t('results.col.result')}</th>
                  </tr>
                </thead>
                <tbody>
                  {a.attempts.map((at) => (
                    <tr key={at.id} className={at.annulment ? 'fs-annulled' : undefined}>
                      <td>
                        {details ? (
                          <Link href={`/results/${at.id}`} className="ui-link">
                            {t('results.attemptNo', { n: at.number })}
                          </Link>
                        ) : (
                          t('results.attemptNo', { n: at.number })
                        )}
                      </td>
                      <td>{formatDateTime(at.started_at)}</td>
                      <td>{formatDuration(at.spent_sec)}</td>
                      <td>
                        {at.status === 'finished' && (
                          <div className="fs-score">
                            {t('results.score', { score: formatScore(at.score), max: formatScore(at.max_score), percent: formatScore(at.percent) })}
                          </div>
                        )}
                        <VerdictTag attempt={at} />
                        {at.annulment && <AnnulledMark annulment={at.annulment} />}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      ))}
    </Card>
  )
}
