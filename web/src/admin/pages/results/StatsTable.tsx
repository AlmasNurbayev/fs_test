import { Link } from 'wouter'

import type { Schemas } from '@shared/api'

import { useI18n } from '../../i18n'
import { TextInput } from '../../ui/inputs'
import { formatScore } from './resultUtils'

export type TestStats = Schemas['TestStats']

/** Период «с — по» по дате назначения (решение 116). */
export function PeriodInputs({ from, to, onChange }: { from: string; to: string; onChange: (change: { from?: string; to?: string }) => void }) {
  const { t } = useI18n()
  return (
    <>
      <TextInput type="date" name="from" label={t('report.from')} value={from} onChange={(v) => onChange({ from: v })} />
      <TextInput type="date" name="to" label={t('report.to')} value={to} onChange={(v) => onChange({ to: v })} />
    </>
  )
}

/** Распределение процентов по 10 % — столбики с числом попыток (FR-RJ-1). */
export function Distribution({ counts }: { counts: number[] }) {
  const { t } = useI18n()
  const top = Math.max(1, ...counts)
  return (
    <span className="fs-dist">
      <span className="visually-hidden">{t('report.distributionLabel', { values: counts.join(', ') })}</span>
      {counts.map((n, i) => (
        <span
          key={i}
          aria-hidden
          className="fs-dist__bar"
          style={{ height: `${Math.round((n / top) * 100)}%` }}
          title={t('report.bucket', { from: i * 10, to: i === 9 ? 100 : i * 10 + 9, n })}
        />
      ))}
    </span>
  )
}

const pct = (v: number | null) => (v === null ? '—' : `${formatScore(v)} %`)

/**
 * Сводка по тестированиям и итог (FR-RJ-1, FR-CL-6): счётчики по назначениям, средний и
 * медианный процент и распределение — по действительным попыткам.
 */
export function StatsTable({ tests, total, showProject, testHref }: {
  tests: TestStats[]
  total: TestStats
  showProject?: boolean
  testHref?: (s: TestStats) => string
}) {
  const { t } = useI18n()
  if (tests.length === 0) return <p className="ui-muted">{t('report.noData')}</p>
  const row = (s: TestStats, key: string, title: React.ReactNode) => (
    <tr key={key} className={s.test_id === null ? 'fs-total' : undefined}>
      <td>{title}</td>
      <td className="fs-num">{s.assigned}</td>
      <td className="fs-num">{s.started}</td>
      <td className="fs-num">{s.finished}</td>
      <td className="fs-num">{s.passed}</td>
      <td className="fs-num">{s.annulled}</td>
      <td className="fs-num">{pct(s.mean_percent)}</td>
      <td className="fs-num">{pct(s.median_percent)}</td>
      <td>{s.attempts > 0 ? <Distribution counts={s.distribution} /> : '—'}</td>
    </tr>
  )
  return (
    <div className="ui-table-wrap">
      <table className="ui-table">
        <thead>
          <tr>
            <th>{t('report.col.test')}</th>
            <th className="fs-num">{t('report.col.assigned')}</th>
            <th className="fs-num">{t('report.col.started')}</th>
            <th className="fs-num">{t('report.col.finished')}</th>
            <th className="fs-num">{t('report.col.passed')}</th>
            <th className="fs-num">{t('report.col.annulled')}</th>
            <th className="fs-num">{t('report.col.mean')}</th>
            <th className="fs-num">{t('report.col.median')}</th>
            <th>{t('report.col.distribution')}</th>
          </tr>
        </thead>
        <tbody>
          {tests.map((s) =>
            row(
              s,
              String(s.test_id),
              <>
                {testHref ? (
                  <Link href={testHref(s)} className="ui-link">
                    {s.test_name ?? s.test_name_kk}
                  </Link>
                ) : (
                  (s.test_name ?? s.test_name_kk)
                )}
                {showProject && <div className="ui-muted">{s.project_name}</div>}
              </>,
            ),
          )}
          {tests.length > 1 && row(total, 'total', <strong>{t('report.total')}</strong>)}
        </tbody>
      </table>
      <p className="ui-muted ui-small">{t('report.statsHint')}</p>
    </div>
  )
}
