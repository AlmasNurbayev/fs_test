import { useMutation, useQueryClient } from '@tanstack/react-query'

import { api, unwrap, type Schemas } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { SwitchInput } from '../../ui/inputs'
import { toast } from '../../ui/toast'

/**
 * Выдача сертификатов у назначенного тестирования (FR-RE-6, решение 130): форма такого
 * тестирования только для просмотра, а этот переключатель работает — на вопросы и баллы он не
 * влияет. При включении сервер сразу выдаёт сертификаты уже сдавшим и сообщает, сколько.
 */
export function CertificateSwitch({ test }: { test: Schemas['Test'] }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const save = useMutation({
    mutationFn: (on: boolean) =>
      unwrap(api.PUT('/tests/{testId}/certificates', { params: { path: { testId: test.id } }, body: { issue_certificate: on } })),
    onSuccess: (r) => {
      qc.setQueryData(['tests', test.id], r.test)
      void qc.invalidateQueries({ queryKey: ['reports'] })
      void qc.invalidateQueries({ queryKey: ['certificates'] })
      toast.success(r.issued > 0 ? t('test.certificateIssued', { n: r.issued }) : t('common.saved'))
    },
    onError: (e) => toast.error(errorText(e, tryT)),
  })
  return (
    <SwitchInput
      label={t('test.certificateIssue')}
      hint={t('test.certificateHint')}
      value={test.issue_certificate}
      onChange={(on) => save.mutate(on)}
      disabled={save.isPending || test.status === 'archived'}
    />
  )
}
