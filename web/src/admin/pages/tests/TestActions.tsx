import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useLocation } from 'wouter'

import { api, can as allowed, isApiError, unwrap, type Test } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { useMe } from '@shared/session'

import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert } from '../../ui/Card'
import { Select } from '../../ui/inputs'
import { ConfirmButton, Modal } from '../../ui/overlays'
import { toast } from '../../ui/toast'
import { testActions, type TestAction } from './testForm'

/**
 * Статус, копия и удаление тестирования (FR-T-12…14, решение 90). Пока в форме есть
 * несохранённые правки, действия недоступны: смена статуса перечитывает карточку.
 */
export function TestActions({ test: x, dirty }: { test: Test; dirty: boolean }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const [copying, setCopying] = useState(false)
  const assigns = allowed(useMe().data, 'assignments.manage')
  const path = { params: { path: { testId: x.id } } }

  const change = useMutation({
    mutationFn: (action: TestAction) => unwrap(api.POST(`/tests/{testId}/${action}`, path)),
    onSuccess: async (saved, action) => {
      qc.setQueryData(['tests', x.id], saved)
      await qc.invalidateQueries({ queryKey: ['tests', 'list'] })
      toast.success(t(`test.done.${action}`))
    },
  })
  const remove = useMutation({
    mutationFn: () => unwrap(api.DELETE('/tests/{testId}', path)),
    onSuccess: async () => {
      navigate(`/projects/${x.project_id}?tab=tests`)
      qc.removeQueries({ queryKey: ['tests', x.id] })
      await qc.invalidateQueries({ queryKey: ['tests', 'list'] })
      toast.success(t('test.deleted'))
    },
    onError: (err: unknown) => toast.error(errorText(err, tryT)),
  })
  const can = testActions(x)
  // При публикации поля не прошли только из-за темы правила в архиве.
  const problem = isApiError(change.error, 'validation_failed') ? t('test.publishTopics') : errorText(change.error, tryT)
  const button = (action: TestAction, primary?: boolean) => (
    <Button
      variant={primary ? 'primary' : 'secondary'}
      isDisabled={dirty}
      loading={change.isPending && change.variables === action}
      onPress={() => change.mutate(action)}
    >
      {t(`test.action.${action}`)}
    </Button>
  )

  return (
    <div className="fs-test-actions">
      <div className="fs-row-actions">
        {assigns && x.status === 'published' && x.project_active && (
          <Button variant="primary" isDisabled={dirty} onPress={() => navigate(`/assignments/new?test=${x.id}`)}>
            {t('test.assign')}
          </Button>
        )}
        {assigns && x.first_assigned_at !== null && (
          <Button onPress={() => navigate(`/assignments?test=${x.id}`)}>{t('test.assignments')}</Button>
        )}
        {can.publish && button('publish', true)}
        {can.restore && button('restore', true)}
        {can.unpublish && button('unpublish')}
        <Button isDisabled={dirty} onPress={() => setCopying(true)}>
          {t('test.copy')}
        </Button>
        {can.archive && (
          <ConfirmButton variant="secondary" question={t('test.archiveConfirm')} disabled={dirty} onConfirm={() => change.mutate('archive')}>
            {t('test.action.archive')}
          </ConfirmButton>
        )}
        {can.remove && (
          <ConfirmButton question={t('test.deleteConfirm')} disabled={dirty} loading={remove.isPending} onConfirm={() => remove.mutate()}>
            {t('test.delete')}
          </ConfirmButton>
        )}
      </div>
      {dirty && <p className="ui-muted">{t('test.saveFirst')}</p>}
      {!x.project_active && <p className="ui-muted">{t('test.projectArchived')}</p>}
      {change.isError && <Alert tone="error" title={problem} />}
      {copying && <CopyModal test={x} onClose={() => setCopying(false)} />}
    </div>
  )
}

/** Копия в этот или другой действующий проект (FR-T-13); чужому клиенту материал не уходит. */
function CopyModal({ test: x, onClose }: { test: Test; onClose: () => void }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const [project, setProject] = useState<string | undefined>(x.project_active ? String(x.project_id) : undefined)
  const projects = useQuery({
    queryKey: ['projects', 'active-options'],
    queryFn: () => unwrap(api.GET('/projects', { params: { query: { is_active: true, sort: 'client', limit: 200 } } })),
  })
  // Тестирование с материалом клиента копируется только внутри его проектов (FR-OWN-3).
  const clientOnly = x.rules.some((r) => r.owner_client_id !== null)
  const options = (projects.data?.items ?? [])
    .filter((p) => !clientOnly || p.client_id === x.client_id)
    .map((p) => ({ value: String(p.id), label: `${p.client_name}: ${p.name}` }))

  const copy = useMutation({
    mutationFn: () =>
      unwrap(api.POST('/tests/{testId}/copy', { params: { path: { testId: x.id } }, body: { project_id: Number(project) } })),
    onSuccess: async (saved) => {
      qc.setQueryData(['tests', saved.id], saved)
      await qc.invalidateQueries({ queryKey: ['tests', 'list'] })
      toast.success(t('test.copied'))
      onClose()
      navigate(`/tests/${saved.id}`)
    },
  })

  return (
    <Modal
      isOpen
      onClose={onClose}
      title={t('test.copyTitle')}
      footer={
        <>
          <Button onPress={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" isDisabled={project === undefined} loading={copy.isPending} onPress={() => copy.mutate()}>
            {t('test.copy')}
          </Button>
        </>
      }
    >
      <Select label={t('tests.project')} value={project} onChange={setProject} options={options} required />
      {clientOnly && <p className="ui-muted">{t('test.copyClientOnly')}</p>}
      {copy.isError && <Alert tone="error" title={errorText(copy.error, tryT)} />}
    </Modal>
  )
}
