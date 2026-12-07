import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { useLocation } from 'wouter'

import { api, isApiError, unwrap, type Topic } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { textOrNull, topicSchema, type TopicForm } from '@shared/schemas'

import { TextAreaField, TextField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert } from '../../ui/Card'
import { Modal } from '../../ui/overlays'

/**
 * Новая тема владельца или подтема (FR-PT-1a). Подтема получает владельца родителя;
 * после создания открывается карточка новой темы.
 */
export function TopicCreateModal({ clientId, parent, onClose }: {
  /** Владелец корневой темы: null — библиотека организатора. */
  clientId: number | null
  parent?: Topic
  onClose: () => void
}) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const { control, handleSubmit, setError } = useForm<TopicForm>({
    resolver: zodResolver(topicSchema),
    defaultValues: { name: '', name_kk: '', description: '', is_active: true },
  })
  const create = useMutation({
    mutationFn: (v: TopicForm) =>
      unwrap(
        api.POST('/topics', {
          body: {
            ...(parent ? { parent_id: parent.id } : { owner_client_id: clientId }),
            name: v.name,
            name_kk: textOrNull(v.name_kk),
            description: textOrNull(v.description),
          },
        }),
      ),
    onSuccess: async (topic) => {
      await qc.invalidateQueries({ queryKey: ['topics'] })
      navigate(`/topics/${topic.id}`)
    },
    onError: (err) => {
      applyServerErrors(err, setError, ['name', 'name_kk', 'description'], tryT)
      if (isApiError(err, 'already_exists')) setError('name', { type: 'server', message: t('topic.nameTaken') })
    },
  })
  const showAlert = create.isError && !isApiError(create.error, 'validation_failed') && !isApiError(create.error, 'already_exists')

  return (
    <Modal
      isOpen
      title={parent ? t('topic.createSub', { name: parent.name }) : t('topics.create')}
      onClose={onClose}
      footer={
        <>
          <Button onPress={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" type="submit" form="create-topic" loading={create.isPending}>
            {t('common.create')}
          </Button>
        </>
      }
    >
      <form id="create-topic" noValidate onSubmit={handleSubmit((v) => create.mutate(v))}>
        <TextField control={control} name="name" label={t('topic.name')} hint={t('topic.nameHint')} autoComplete="off" required />
        <TextField control={control} name="name_kk" label={t('topic.nameKk')} hint={t('topic.nameKkHint')} autoComplete="off" />
        <TextAreaField control={control} name="description" label={t('topic.description')} rows={3} />
        {showAlert && <Alert tone="error" title={errorText(create.error, tryT)} />}
      </form>
    </Modal>
  )
}
