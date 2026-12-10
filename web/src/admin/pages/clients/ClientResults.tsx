import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'

import { api, can, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { useMe } from '@shared/session'

import { useI18n } from '../../i18n'
import { Alert } from '../../ui/Card'
import { periodQuery } from '../results/reportParams'
import { PeriodInputs, StatsTable } from '../results/StatsTable'

/** Сводка результатов клиента по тестированиям всех проектов (FR-CL-6). */
export function ClientResults({ clientId }: { clientId: number }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const [period, setPeriod] = useState({ from: '', to: '' })
  const query = periodQuery(period)
  const stats = useQuery({
    queryKey: ['reports', 'client', clientId, query],
    queryFn: () => unwrap(api.GET('/reports/clients/{clientId}', { params: { path: { clientId }, query } })),
    placeholderData: keepPreviousData,
  })
  return (
    <>
      <div className="fs-filters">
        <PeriodInputs from={period.from} to={period.to} onChange={(change) => setPeriod((p) => ({ ...p, ...change }))} />
      </div>
      {stats.isError && <Alert tone="error" title={errorText(stats.error, tryT)} />}
      {stats.isPending && <p className="ui-muted">{t('common.loading')}</p>}
      {stats.data && (
        <StatsTable
          tests={stats.data.tests}
          total={stats.data.total}
          showProject
          testHref={(s) => (can(me, 'tests.manage') ? `/tests/${s.test_id}?tab=results` : `/reports/projects/${s.project_id}?test=${s.test_id}`)}
        />
      )}
    </>
  )
}
