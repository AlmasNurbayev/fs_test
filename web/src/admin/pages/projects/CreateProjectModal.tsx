import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { useLocation } from 'wouter'

import { api, isApiError, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { projectSchema, type ProjectForm } from '@shared/schemas'

import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert } from '../../ui/Card'
import { Modal } from '../../ui/overlays'
import { ProjectFields } from './ProjectFields'
import { emptyProject, PROJECT_FIELDS, projectBody } from './projectForm'

/** Новый проект клиента (FR-PT-1). */
export function CreateProjectModal({ clientId, onClose }: { clientId: number; onClose: () => void }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const { control, handleSubmit, setError } = useForm<ProjectForm>({
    resolver: zodResolver(projectSchema),
    defaultValues: emptyProject,
  })
  const create = useMutation({
    mutationFn: (v: ProjectForm) => unwrap(api.POST('/projects', { body: { client_id: clientId, ...projectBody(v) } })),
    onSuccess: async (p) => {
      await qc.invalidateQueries({ queryKey: ['projects'] })
      navigate(`/projects/${p.id}`)
    },
    onError: (err) => applyServerErrors(err, setError, PROJECT_FIELDS, tryT),
  })
  const showAlert = create.isError && !isApiError(create.error, 'validation_failed')

  return (
    <Modal
      isOpen
      title={t('projects.create')}
      onClose={onClose}
      footer={
        <>
          <Button onPress={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" type="submit" form="create-project" loading={create.isPending}>
            {t('common.create')}
          </Button>
        </>
      }
    >
      <form id="create-project" noValidate onSubmit={handleSubmit((v) => create.mutate(v))}>
        <ProjectFields control={control} />
        {showAlert && <Alert tone="error" title={errorText(create.error, tryT)} />}
      </form>
    </Modal>
  )
}
