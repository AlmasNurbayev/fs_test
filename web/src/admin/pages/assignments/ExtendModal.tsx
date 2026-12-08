import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'

import { api, isApiError, unwrap, type Assignment } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert } from '../../ui/Card'
import { NativeSelectInput, TextInput } from '../../ui/inputs'
import { Modal } from '../../ui/overlays'
import { timeZones } from './assignmentUtils'

/** Перенос срока отмеченным (FR-AS-7). Сократить срок нельзя — это проверяет сервер. */
export function ExtendModal({ selected, onClose, onDone, onRejected }: {
  selected: Assignment[]
  onClose: () => void
  onDone: () => void
  /** Часть назначений не подходит: причины показывает список. */
  onRejected: (err: unknown) => void
}) {
  const { t, tryT } = useI18n()
  const [endsAt, setEndsAt] = useState('')
  const [zone, setZone] = useState(selected[0]?.time_zone ?? 'Asia/Almaty')
  const extend = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST('/assignments/extend', {
          body: { assignment_ids: selected.map((a) => a.id), ends_at: endsAt, time_zone: zone },
        }),
      ),
    onSuccess: onDone,
    onError: (err) => {
      if (isApiError(err, 'assignments_rejected')) onRejected(err)
    },
  })
  const fields = isApiError(extend.error, 'validation_failed') ? extend.error.fields : {}

  return (
    <Modal
      isOpen
      onClose={onClose}
      title={t('assignments.extendTitle', { n: selected.length })}
      footer={
        <>
          <Button onPress={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" isDisabled={endsAt === ''} loading={extend.isPending} onPress={() => extend.mutate()}>
            {t('assignments.extend')}
          </Button>
        </>
      }
    >
      <TextInput
        label={t('assign.endsAt')}
        name="ends_at"
        type="datetime-local"
        value={endsAt}
        onChange={setEndsAt}
        error={fields.ends_at && fieldText(fields.ends_at, tryT)}
        required
      />
      <NativeSelectInput label={t('assign.timeZone')} value={zone} onChange={setZone} options={timeZones(zone)} required />
      {extend.isError && !isApiError(extend.error, 'validation_failed') && <Alert tone="error" title={errorText(extend.error, tryT)} />}
    </Modal>
  )
}
