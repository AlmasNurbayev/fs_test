import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Cell, Column, Link as AriaLink, Row, Table, TableBody, TableHeader } from 'react-aria-components'

import { api, unwrap, type DisableImpact } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { ImpactAlert } from '../../components/DisableImpact'
import { fetchImpact, hasImpact } from '../../components/impactApi'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Tag } from '../../ui/Card'
import { SearchInput, Select } from '../../ui/inputs'
import { Modal } from '../../ui/overlays'
import { Pagination } from '../../ui/Pagination'
import { toast } from '../../ui/toast'
import { useRuleTopics } from '../tests/testRefs'

const PAGE_SIZE = 20

type Status = 'issued' | 'excluded'

/**
 * Вопросы, которые могут попасть в тестирования клиента, и их отключение только для него
 * (FR-Q-10). Перед отключением — предупреждение, если тестированию перестанет хватать.
 */
export function ClientQuestions({ clientId }: { clientId: number }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [status, setStatus] = useState<Status | undefined>(undefined)
  const [topic, setTopic] = useState<string | undefined>(undefined)
  const [q, setQ] = useState('')
  const [page, setPage] = useState(1)
  const [confirm, setConfirm] = useState<{ id: number; impact: DisableImpact } | null>(null)
  const topics = useRuleTopics(clientId)
  const list = useQuery({
    queryKey: ['questions', 'client', clientId, { status, topic, q, page }],
    queryFn: () =>
      unwrap(
        api.GET('/clients/{clientId}/questions', {
          params: {
            path: { clientId },
            query: {
              excluded: status === undefined ? undefined : status === 'excluded',
              topic_id: topic === undefined ? undefined : Number(topic),
              subtopics: topic === undefined ? undefined : true,
              q: q || undefined,
              limit: PAGE_SIZE,
              offset: (page - 1) * PAGE_SIZE,
            },
          },
        }),
      ),
    placeholderData: keepPreviousData,
  })

  const onError = (err: unknown) => toast.error(errorText(err, tryT))
  const toggle = useMutation({
    mutationFn: ({ id, excluded }: { id: number; excluded: boolean }) => {
      const params = { params: { path: { clientId, questionId: id } } }
      return unwrap(
        excluded
          ? api.PUT('/clients/{clientId}/questions/{questionId}/exclusion', params)
          : api.DELETE('/clients/{clientId}/questions/{questionId}/exclusion', params),
      )
    },
    onSuccess: async (_, { excluded }) => {
      setConfirm(null)
      // Подсчёты вопросов у тестирований клиента изменились.
      await Promise.all([qc.invalidateQueries({ queryKey: ['questions', 'client', clientId] }), qc.invalidateQueries({ queryKey: ['tests'] })])
      toast.success(t(excluded ? 'clientQuestions.disabled' : 'clientQuestions.enabled'))
    },
    onError,
  })
  const disable = useMutation({
    mutationFn: (id: number) => fetchImpact([id], clientId),
    onSuccess: (impact, id) => (hasImpact(impact) ? setConfirm({ id, impact }) : toggle.mutate({ id, excluded: true })),
    onError,
  })
  const busy = (id: number) =>
    (disable.isPending && disable.variables === id) || (toggle.isPending && toggle.variables.id === id)
  // Новый фильтр — снова с первой страницы.
  const filter = <T,>(set: (v: T) => void) => (v: T) => {
    set(v)
    setPage(1)
  }

  return (
    <>
      <p className="ui-muted">{t('clientQuestions.hint')}</p>
      <div className="fs-filters">
        <Select label={t('question.topic')} allLabel={t('common.all')} value={topic} onChange={filter(setTopic)} options={topics} />
        <Select<Status>
          label={t('clientQuestions.status')}
          allLabel={t('common.all')}
          value={status}
          onChange={filter(setStatus)}
          options={[
            { value: 'issued', label: t('clientQuestions.issued') },
            { value: 'excluded', label: t('clientQuestions.excluded') },
          ]}
        />
        <SearchInput label={t('question.text')} placeholder={t('clientQuestions.search')} defaultValue={q} onSubmit={filter(setQ)} />
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <div className="ui-table-wrap">
        <Table aria-label={t('client.tabQuestions')} className="ui-table" data-busy={list.isFetching || undefined}>
          <TableHeader>
            <Column id="id">№</Column>
            <Column id="text" isRowHeader>
              {t('question.text')}
            </Column>
            <Column id="topic">{t('question.topic')}</Column>
            <Column id="status">{t('clientQuestions.status')}</Column>
            <Column id="action">{t('clientQuestions.action')}</Column>
          </TableHeader>
          <TableBody
            items={list.data?.items ?? []}
            // Строка зависит не только от своего элемента, но и от идущего запроса.
            dependencies={[disable.isPending, toggle.isPending]}
            renderEmptyState={() => <div className="ui-table__empty">{list.isPending ? t('common.loading') : t('question.empty')}</div>}
          >
            {({ question: x, excluded }) => (
              <Row id={x.id}>
                <Cell>{x.id}</Cell>
                <Cell>
                  <AriaLink href={`/questions/${x.id}`} className="ui-link fs-clamp">
                    {x.text ?? <span lang="kk">{x.text_kk}</span>}
                  </AriaLink>
                </Cell>
                <Cell>
                  {x.topic_name}
                  <div className="ui-muted">{x.owner_name ?? t('topics.library')}</div>
                </Cell>
                <Cell>
                  {excluded ? <Tag>{t('clientQuestions.excluded')}</Tag> : <Tag tone="success">{t('clientQuestions.issued')}</Tag>}
                </Cell>
                <Cell>
                  <Button
                    size="sm"
                    loading={busy(x.id)}
                    aria-label={t(excluded ? 'clientQuestions.enableOne' : 'clientQuestions.disableOne', { id: x.id })}
                    onPress={() => (excluded ? toggle.mutate({ id: x.id, excluded: false }) : disable.mutate(x.id))}
                  >
                    {t(excluded ? 'clientQuestions.enable' : 'clientQuestions.disable')}
                  </Button>
                </Cell>
              </Row>
            )}
          </TableBody>
        </Table>
      </div>
      <Pagination page={page} pageSize={PAGE_SIZE} total={list.data?.total ?? 0} onChange={setPage} />
      {confirm && (
        <Modal
          isOpen
          onClose={() => setConfirm(null)}
          title={t('clientQuestions.confirm', { id: confirm.id })}
          footer={
            <>
              <Button onPress={() => setConfirm(null)}>{t('common.cancel')}</Button>
              <Button variant="danger" loading={toggle.isPending} onPress={() => toggle.mutate({ id: confirm.id, excluded: true })}>
                {t('clientQuestions.disable')}
              </Button>
            </>
          }
        >
          <ImpactAlert impact={confirm.impact} />
        </Modal>
      )}
    </>
  )
}
