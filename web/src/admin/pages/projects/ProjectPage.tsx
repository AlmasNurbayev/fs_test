import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { useForm } from 'react-hook-form'
import { Link, useLocation, useSearch } from 'wouter'

import { api, can, isApiError, unwrap, type Project } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'
import { projectSchema, type ProjectForm } from '@shared/schemas'
import { useMe } from '@shared/session'

import { ClientRef } from '../../components/OwnerLinks'
import { SwitchField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Card, Result, Tag } from '../../ui/Card'
import { ConfirmButton } from '../../ui/overlays'
import { Tabs } from '../../ui/Tabs'
import { toast } from '../../ui/toast'
import { ProjectTests } from '../tests/ProjectTests'
import { ProjectFields } from './ProjectFields'
import { PROJECT_FIELDS, projectBody, projectToForm } from './projectForm'

/**
 * Карточка проекта (FR-PT-1) на двух вкладках: основные данные (правка, архивация и удаление —
 * администратор и менеджер своих клиентов; методист только смотрит, решение 26) и тестирования.
 * `?tab=tests` открывает вторую. Клиент проекта не меняется.
 */
export default function ProjectPage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const tab = new URLSearchParams(useSearch()).get('tab') ?? undefined
  const project = useQuery({
    queryKey: ['projects', id],
    queryFn: () => unwrap(api.GET('/projects/{projectId}', { params: { path: { projectId: id } } })),
  })
  const back = (href: string) => (
    <Link href={href} className="ui-link">
      {t('project.toClient')}
    </Link>
  )

  if (project.isLoading) return <Loading label={t('common.loading')} />
  if (project.isError || !project.data) return <Result title={errorText(project.error, tryT)} actions={back('/clients')} />
  const p = project.data
  const manage = can(me, 'clients.manage')
  const main = (
    <>
      <p className="ui-muted">
        <ClientRef id={p.client_id} name={p.client_name} /> · {t('project.createdAt', { at: formatDateTime(p.created_at) })} ·{' '}
        {p.is_active ? <Tag tone="success">{t('projects.active')}</Tag> : <Tag>{t('projects.archived')}</Tag>}
      </p>
      {manage ? <EditProjectForm key={p.updated_at} project={p} /> : <ProjectDetails project={p} />}
      {manage && <DeleteProject project={p} />}
    </>
  )
  return (
    <Card
      title={t('project.title', { name: p.name })}
      extra={
        <span className="fs-row-actions">
          {can(me, 'reports.project') && (
            <Link href={`/reports/projects/${p.id}`} className="ui-link">
              {t('report.projectLink')}
            </Link>
          )}
          {back(`/clients/${p.client_id}?tab=projects`)}
        </span>
      }
    >
      {can(me, 'tests.manage') ? (
        // key: при переходе к другому проекту — снова первая вкладка и чистые формы.
        <Tabs
          key={p.id}
          label={t('project.tabs')}
          defaultId={tab}
          items={[
            { id: 'main', title: t('project.tabMain'), content: main },
            { id: 'tests', title: t('tests.title'), content: <ProjectTests project={p} /> },
          ]}
        />
      ) : (
        main
      )}
    </Card>
  )
}

function ProjectDetails({ project: p }: { project: Project }) {
  const { t } = useI18n()
  const rows: [string, string | null][] = [
    [t('project.description'), p.description],
  ]
  return (
    <dl className="fs-details">
      {rows.map(([label, value]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>{value ?? '—'}</dd>
        </div>
      ))}
    </dl>
  )
}

function EditProjectForm({ project }: { project: Project }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const { control, handleSubmit, setError, reset } = useForm<ProjectForm>({
    resolver: zodResolver(projectSchema),
    defaultValues: projectToForm(project),
  })
  useEffect(() => reset(projectToForm(project)), [project, reset])

  const save = useMutation({
    mutationFn: (v: ProjectForm) =>
      unwrap(
        api.PUT('/projects/{projectId}', {
          params: { path: { projectId: project.id } },
          body: { ...projectBody(v), is_active: v.is_active },
        }),
      ),
    onSuccess: async (p) => {
      qc.setQueryData(['projects', project.id], p)
      await qc.invalidateQueries({ queryKey: ['projects'] })
      if (p.is_active === project.is_active) toast.success(t('common.saved'))
      else toast.success(p.is_active ? t('project.restored') : t('project.archived'))
    },
    onError: (err) => applyServerErrors(err, setError, PROJECT_FIELDS, tryT),
  })
  const showAlert = save.isError && !isApiError(save.error, 'validation_failed')

  return (
    <form noValidate onSubmit={handleSubmit((v) => save.mutate(v))} className="fs-narrow-form">
      <ProjectFields control={control} />
      <SwitchField control={control} name="is_active" label={t('project.active')} hint={t('project.activeHint')} />
      {showAlert && <Alert tone="error" title={errorText(save.error, tryT)} />}
      <Button variant="primary" type="submit" loading={save.isPending}>
        {t('common.save')}
      </Button>
    </form>
  )
}

/** Удаление проекта без тестирований; с тестированиями — только архив (FR-PT-1). */
function DeleteProject({ project }: { project: Project }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const remove = useMutation({
    mutationFn: () => unwrap(api.DELETE('/projects/{projectId}', { params: { path: { projectId: project.id } } })),
    onSuccess: async () => {
      qc.removeQueries({ queryKey: ['projects', project.id] })
      await qc.invalidateQueries({ queryKey: ['projects'] })
      toast.success(t('project.deleted'))
      navigate(`/clients/${project.client_id}?tab=projects`)
    },
    onError: (err: unknown) => toast.error(errorText(err, tryT)),
  })
  return (
    <div className="fs-section">
      <p className="ui-muted">{t('project.deleteHint')}</p>
      <ConfirmButton question={t('project.deleteConfirm')} onConfirm={() => remove.mutate()} loading={remove.isPending}>
        {t('project.delete')}
      </ConfirmButton>
    </div>
  )
}
