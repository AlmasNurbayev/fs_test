import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'

import { api, isApiError, unwrap, type QuestionSummary } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'

import { DisableWarning } from '../../components/DisableImpact'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert } from '../../ui/Card'
import { Select } from '../../ui/inputs'
import { ConfirmButton, Modal } from '../../ui/overlays'
import { toast } from '../../ui/toast'
import { bulkProblems } from './bulkProblems'
import { useTopicOptions } from './questionRefs'

type Action = { action: 'move'; topic_id: number } | { action: 'deactivate' } | { action: 'delete' }

/**
 * Массовые действия над отмеченными вопросами (FR-Q-5): сменить тему, отключить, удалить.
 * Сервер выполняет действие целиком или никак и называет вопросы, которые мешают.
 */
export function QuestionBulkActions({ selected, onSelect }: { selected: QuestionSummary[]; onSelect: (ids: number[]) => void }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [moving, setMoving] = useState(false)
  const [disabling, setDisabling] = useState(false)
  const ids = selected.map((q) => q.id)
  const owners = new Set(selected.map((q) => q.owner_client_id))

  const run = useMutation({
    mutationFn: (a: Action) => unwrap(api.POST('/questions/bulk', { body: { ...a, ids } })),
    onSuccess: async ({ changed }, a) => {
      setMoving(false)
      setDisabling(false)
      onSelect([])
      await Promise.all([qc.invalidateQueries({ queryKey: ['questions'] }), qc.invalidateQueries({ queryKey: ['topics'] })])
      toast.success(t(`question.bulkDone.${a.action}`, { n: changed }))
    },
    onError: () => {
      setMoving(false)
      setDisabling(false)
    },
  })
  // Отметки сменились — прежний отказ их уже не описывает.
  const problems = bulkProblems(run.error).filter((p) => ids.includes(p.id))
  const otherError = run.isError && !isApiError(run.error, 'bulk_rejected') ? errorText(run.error, tryT) : undefined

  if (selected.length === 0) return null
  return (
    <div className="fs-bulk">
      <div className="fs-row-actions">
        <strong>{t('question.selected', { n: selected.length })}</strong>
        <Button size="sm" isDisabled={owners.size > 1} onPress={() => setMoving(true)}>
          {t('question.bulkMove')}
        </Button>
        <Button size="sm" onPress={() => setDisabling(true)}>
          {t('question.bulkDeactivate')}
        </Button>
        <ConfirmButton
          size="sm"
          question={t('question.bulkDeleteConfirm', { n: selected.length })}
          onConfirm={() => run.mutate({ action: 'delete' })}
          loading={run.isPending}
        >
          {t('question.bulkDelete')}
        </ConfirmButton>
        <Button size="sm" variant="quiet" onPress={() => onSelect([])}>
          {t('question.unselect')}
        </Button>
      </div>
      {owners.size > 1 && <p className="ui-muted">{t('question.bulkMoveOwners')}</p>}
      {otherError && <Alert tone="error" title={otherError} />}
      {problems.length > 0 && (
        <Alert tone="error" title={t('error.bulk_rejected')}>
          <ul className="fs-answers">
            {problems.map((p) => (
              <li key={p.id}>
                {t('question.number', { id: p.id })} — {fieldText(`bulk_${p.code}`, tryT)}
              </li>
            ))}
          </ul>
          <Button size="sm" onPress={() => onSelect(ids.filter((id) => !problems.some((p) => p.id === id)))}>
            {t('question.unselectProblems')}
          </Button>
        </Alert>
      )}
      {disabling && (
        <Modal
          isOpen
          onClose={() => setDisabling(false)}
          title={t('question.bulkDeactivateConfirm', { n: selected.length })}
          footer={
            <>
              <Button onPress={() => setDisabling(false)}>{t('common.cancel')}</Button>
              <Button variant="danger" loading={run.isPending} onPress={() => run.mutate({ action: 'deactivate' })}>
                {t('question.bulkDeactivate')}
              </Button>
            </>
          }
        >
          <p>{t('question.bulkDeactivateHint')}</p>
          <DisableWarning questionIds={selected.filter((q) => q.is_active).map((q) => q.id)} />
        </Modal>
      )}
      {moving && (
        <MoveModal
          ownerClientId={selected[0]?.owner_client_id ?? null}
          count={selected.length}
          pending={run.isPending}
          onClose={() => setMoving(false)}
          onMove={(topicId) => run.mutate({ action: 'move', topic_id: topicId })}
        />
      )}
    </div>
  )
}

function MoveModal({ ownerClientId, count, pending, onClose, onMove }: {
  ownerClientId: number | null
  count: number
  pending: boolean
  onClose: () => void
  onMove: (topicId: number) => void
}) {
  const { t } = useI18n()
  const topics = useTopicOptions(ownerClientId)
  const [topic, setTopic] = useState<string | undefined>(undefined)
  return (
    <Modal
      isOpen
      onClose={onClose}
      title={t('question.moveTitle', { n: count })}
      footer={
        <>
          <Button onPress={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" isDisabled={topic === undefined} loading={pending} onPress={() => onMove(Number(topic))}>
            {t('question.move')}
          </Button>
        </>
      }
    >
      <Select label={t('question.topic')} value={topic} onChange={setTopic} options={topics} required />
    </Modal>
  )
}
