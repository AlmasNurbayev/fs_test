import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useForm } from 'react-hook-form'
import { z } from 'zod'

import { api, isApiError, unwrap, type Topic } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { SelectField, TextField } from '../../../form/fields'
import { applyServerErrors } from '../../../form/serverErrors'
import { useI18n } from '../../../i18n'
import { Button } from '../../../ui/Button'
import { Alert } from '../../../ui/Card'
import { Modal } from '../../../ui/overlays'
import { useTopicOptions } from '../questionRefs'

const schema = z.object({
  name: z.string().trim().min(1, 'required').max(200, 'too_long'),
  parent_id: z.string(),
})
type Form = z.infer<typeof schema>

/**
 * Новая тема или подтема у выбранного владельца, не покидая форму импорта (FR-PT-5).
 * После создания тема выбирается в форме.
 */
export function NewTopicModal({ ownerClientId, onCreated, onClose }: {
  ownerClientId: number | null
  onCreated: (topic: Topic) => void
  onClose: () => void
}) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const topics = useTopicOptions(ownerClientId)
  const { control, handleSubmit, setError } = useForm<Form>({
    resolver: zodResolver(schema),
    defaultValues: { name: '', parent_id: '' },
  })
  const create = useMutation({
    mutationFn: (v: Form) =>
      unwrap(
        api.POST('/topics', {
          body: v.parent_id ? { parent_id: Number(v.parent_id), name: v.name } : { owner_client_id: ownerClientId, name: v.name },
        }),
      ),
    onSuccess: async (topic) => {
      await qc.invalidateQueries({ queryKey: ['topics'] })
      onCreated(topic)
    },
    onError: (err) => {
      applyServerErrors(err, setError, ['name', 'parent_id'], tryT)
      if (isApiError(err, 'already_exists')) setError('name', { type: 'server', message: t('topic.nameTaken') })
    },
  })
  const showAlert = create.isError && !isApiError(create.error, 'validation_failed') && !isApiError(create.error, 'already_exists')

  return (
    <Modal
      isOpen
      title={t('import.newTopic')}
      onClose={onClose}
      footer={
        <>
          <Button onPress={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" type="submit" form="import-new-topic" loading={create.isPending}>
            {t('common.create')}
          </Button>
        </>
      }
    >
      {/* Вложенная форма в форме импорта недопустима, поэтому модал не вкладывается в неё (см. ImportForm). */}
      <form id="import-new-topic" noValidate onSubmit={handleSubmit((v) => create.mutate(v))}>
        <TextField control={control} name="name" label={t('topic.name')} autoComplete="off" required />
        <SelectField control={control} name="parent_id" label={t('import.parentTopic')} allLabel={t('import.rootTopic')} options={topics} />
        {showAlert && <Alert tone="error" title={errorText(create.error, tryT)} />}
      </form>
    </Modal>
  )
}
