import { useQuery } from '@tanstack/react-query'
import { Link, useLocation } from 'wouter'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { Loading } from '../../ui/Button'
import { Alert, Card } from '../../ui/Card'
import { Select } from '../../ui/inputs'

/** Новое тестирование из общего списка: сначала выбрать действующий проект (решение 78). */
export function ProjectPicker() {
  const { t, tryT } = useI18n()
  const [, navigate] = useLocation()
  const projects = useQuery({
    queryKey: ['projects', 'active-options'],
    queryFn: () => unwrap(api.GET('/projects', { params: { query: { is_active: true, sort: 'client', limit: 200 } } })),
  })

  if (projects.isPending) return <Loading label={t('common.loading')} />
  const items = projects.data?.items ?? []

  return (
    <Card title={t('test.new')}>
      {projects.isError && <Alert tone="error" title={errorText(projects.error, tryT)} />}
      {projects.isSuccess && items.length === 0 ? (
        <p>
          {t('tests.noProjects')}{' '}
          <Link href="/clients" className="ui-link">
            {t('tests.toClients')}
          </Link>
        </p>
      ) : (
        <>
          <p className="ui-muted">{t('tests.pickProject')}</p>
          <div className="fs-narrow-form">
            <Select
              label={t('tests.project')}
              value={undefined}
              onChange={(id) => id && navigate(`/tests/new?project=${id}`, { replace: true })}
              options={items.map((p) => ({ value: String(p.id), label: `${p.client_name}: ${p.name}` }))}
            />
          </div>
        </>
      )}
    </Card>
  )
}
