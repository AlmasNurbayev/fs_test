import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useSearch } from 'wouter'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { ClientRef, ProjectRef } from '../../components/OwnerLinks'
import { useI18n } from '../../i18n'
import { Loading } from '../../ui/Button'
import { Card, Result } from '../../ui/Card'
import { toast } from '../../ui/toast'
import { TestActions } from './TestActions'
import { TestEditor } from './TestEditor'
import { testToForm, type TestTab } from './testForm'
import { TestStatus } from './TestStatus'

/** Карточка тестирования: правка, пока оно не назначалось (FR-T-14). */
export default function TestPage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [dirty, setDirty] = useState(false)
  const search = useSearch()
  const [tab, setTab] = useState<TestTab>(() => (new URLSearchParams(search).get('tab') === 'questions' ? 'questions' : 'main'))
  const test = useQuery({
    queryKey: ['tests', id],
    queryFn: () => unwrap(api.GET('/tests/{testId}', { params: { path: { testId: id } } })),
  })

  if (test.isLoading) return <Loading label={t('common.loading')} />
  if (test.isError || !test.data) return <Result title={errorText(test.error, tryT)} />
  const x = test.data

  return (
    <Card
      title={t('test.title', { name: x.name ?? x.name_kk ?? '' })}
      extra={
        <Link href={`/projects/${x.project_id}?tab=tests`} className="ui-link">
          {t('test.toProject')}
        </Link>
      }
    >
      <p className="ui-muted">
        <ClientRef id={x.client_id} name={x.client_name} /> · <ProjectRef id={x.project_id} name={x.project_name} /> ·{' '}
        <TestStatus status={x.status} />
      </p>
      <TestActions key={x.id} test={x} dirty={dirty} />
      <TestEditor
        onDirtyChange={setDirty}
        tab={tab}
        onTabChange={setTab}
        key={x.updated_at}
        projectId={x.project_id}
        clientId={x.client_id}
        defaults={testToForm(x)}
        current={x}
        locked={x.first_assigned_at !== null}
        submitLabel={t('common.save')}
        send={(body) => unwrap(api.PUT('/tests/{testId}', { params: { path: { testId: id } }, body }))}
        onSaved={(saved) => {
          qc.setQueryData(['tests', id], saved)
          toast.success(t('common.saved'))
        }}
      />
    </Card>
  )
}
