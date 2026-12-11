import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert } from '../../ui/Card'
import { TextAreaInput } from '../../ui/inputs'
import { Modal } from '../../ui/overlays'
import { toast } from '../../ui/toast'

/**
 * Окно аннулирования результата (FR-AN-1) или его отмены (FR-AN-2): причина обязательна, она
 * пишется в историю попытки. Аннулировать можно сразу несколько попыток с одной причиной.
 * После записи перечитываются попытки и отчёты: аннулированные выпадают из итогов (FR-AN-3).
 */
export function AnnulDialog({ ids, restore = false, onClose }: { ids: number[]; restore?: boolean; onClose: () => void }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [reason, setReason] = useState('')
  const [empty, setEmpty] = useState(false)
  const save = useMutation({
    mutationFn: (text: string) =>
      restore
        ? unwrap(api.POST('/attempts/{attemptId}/restore', { params: { path: { attemptId: ids[0] ?? 0 } }, body: { reason: text } }))
        : unwrap(api.POST('/attempts/annul', { body: { attempt_ids: ids, reason: text } })),
    onSuccess: async () => {
      await Promise.all(['attempts', 'reports', 'assignments'].map((key) => qc.invalidateQueries({ queryKey: [key] })))
      toast.success(restore ? t('annul.restored') : t('annul.done', { n: ids.length }))
      onClose()
    },
  })
  const submit = () => {
    const text = reason.trim()
    setEmpty(text === '')
    if (text !== '') save.mutate(text)
  }
  return (
    <Modal
      isOpen
      onClose={onClose}
      title={restore ? t('annul.restoreTitle') : t('annul.title', { n: ids.length })}
      footer={
        <>
          <Button onPress={onClose}>{t('common.cancel')}</Button>
          <Button variant={restore ? 'primary' : 'danger'} loading={save.isPending} onPress={submit}>
            {restore ? t('annul.restore') : t('annul.submit')}
          </Button>
        </>
      }
    >
      <p>{restore ? t('annul.restoreText') : t('annul.text')}</p>
      <TextAreaInput
        name="reason"
        label={t('annul.reason')}
        value={reason}
        onChange={setReason}
        rows={3}
        required
        error={empty ? t('annul.reasonRequired') : undefined}
      />
      {save.isError && <Alert tone="error" title={errorText(save.error, tryT)} />}
    </Modal>
  )
}
