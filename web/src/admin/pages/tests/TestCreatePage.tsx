import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useLocation, useSearch } from 'wouter'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { ClientRef, ProjectRef } from '../../components/OwnerLinks'
import { useI18n } from '../../i18n'
import { Loading } from '../../ui/Button'
import { Alert, Card, Result } from '../../ui/Card'
import { toast } from '../../ui/toast'
import { NotFoundPage } from '../NotFoundPage'
import { ProjectPicker } from './ProjectPicker'
import { TestEditor } from './TestEditor'
import { emptyTest, type TestTab } from './testForm'

/** Новое тестирование проекта `?project=ID`; без него — сначала выбор проекта. */
export default function TestCreatePage() {
  const { t, tryT } = useI18n()
  const [, navigate] = useLocation()
  const [tab, setTab] = useState<TestTab>('main')
  const param = new URLSearchParams(useSearch()).get('project')
  const projectId = Number(param)
  const valid = Number.isInteger(projectId) && projectId > 0
  const project = useQuery({
    queryKey: ['projects', projectId],
    queryFn: () => unwrap(api.GET('/projects/{projectId}', { params: { path: { projectId } } })),
    enabled: valid,
  })

  if (param === null) return <ProjectPicker />
  if (!valid) return <NotFoundPage />
  if (project.isLoading) return <Loading label={t('common.loading')} />
  if (project.isError || !project.data) return <Result title={errorText(project.error, tryT)} />
  const p = project.data

  return (
    <Card
      title={t('test.new')}
      extra={
        <Link href={`/projects/${p.id}?tab=tests`} className="ui-link">
          {t('test.toProject')}
        </Link>
      }
    >
      <p className="ui-muted">
        <ClientRef id={p.client_id} name={p.client_name} /> · <ProjectRef id={p.id} name={p.name} />
      </p>
      {!p.is_active && <Alert tone="warning" title={t('tests.projectArchived')} />}
      <TestEditor
        key={p.id}
        projectId={p.id}
        clientId={p.client_id}
        defaults={emptyTest}
        tab={tab}
        onTabChange={setTab}
        submitLabel={t('common.create')}
        send={(body) => unwrap(api.POST('/tests', { body: { project_id: p.id, ...body } }))}
        onSaved={(saved) => {
          toast.success(t('test.created'))
          navigate(`/tests/${saved.id}`, { replace: true })
        }}
      />
    </Card>
  )
}
