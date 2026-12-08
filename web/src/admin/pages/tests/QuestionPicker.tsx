import { keepPreviousData, useMutation, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert } from '../../ui/Card'
import { CheckboxInput, SearchInput, Select } from '../../ui/inputs'
import { Modal } from '../../ui/overlays'
import { Pagination } from '../../ui/Pagination'
import { addToList, MAX_LIST_QUESTIONS } from './testForm'
import { useRuleTopics } from './testRefs'

const PAGE_SIZE = 10

/**
 * Выбор вопросов в набор (FR-T-9): вопросы библиотеки и клиента проекта, включённые и не
 * отключённые для него (FR-OWN-2, FR-Q-10). Отметки сохраняются при смене темы и страницы.
 */
export function QuestionPicker({ clientId, inList, onAdd, onClose }: {
  clientId: number
  /** Уже в наборе: отмечены и не снимаются. */
  inList: number[]
  onAdd: (ids: number[]) => void
  onClose: () => void
}) {
  const { t, tryT } = useI18n()
  const [topic, setTopic] = useState<string | undefined>(undefined)
  const [q, setQ] = useState('')
  const [page, setPage] = useState(1)
  const [marked, setMarked] = useState<number[]>([])
  const topics = useRuleTopics(clientId)
  const fetchPage = (limit: number, offset: number) =>
    unwrap(
      api.GET('/clients/{clientId}/questions', {
        params: {
          path: { clientId },
          query: {
            excluded: false,
            topic_id: topic === undefined ? undefined : Number(topic),
            subtopics: topic === undefined ? undefined : true,
            q: q || undefined,
            limit,
            offset,
          },
        },
      }),
    )
  const list = useQuery({
    queryKey: ['questions', 'client', clientId, 'picker', { topic, q, page }],
    queryFn: () => fetchPage(PAGE_SIZE, (page - 1) * PAGE_SIZE),
    placeholderData: keepPreviousData,
  })
  // Все найденные по теме и поиску — не только на странице; не больше, чем вмещает набор.
  const markAll = useMutation({
    mutationFn: async () => {
      const ids: number[] = []
      for (let offset = 0; offset < MAX_LIST_QUESTIONS; offset += 200) {
        const part = await fetchPage(200, offset)
        ids.push(...part.items.map((x) => x.question.id))
        if (offset + 200 >= part.total) break
      }
      return ids
    },
    onSuccess: (ids) => setMarked((old) => addToList(old, ids.filter((id) => !inList.includes(id)))),
  })
  const filter = <T,>(set: (v: T) => void) => (v: T) => {
    set(v)
    setPage(1)
  }
  const toggle = (id: number, on: boolean) => setMarked((old) => (on ? addToList(old, [id]) : old.filter((x) => x !== id)))
  const over = inList.length + marked.length > MAX_LIST_QUESTIONS

  return (
    <Modal
      isOpen
      wide
      onClose={onClose}
      title={t('picker.title')}
      footer={
        <>
          <Button onPress={onClose}>{t('common.cancel')}</Button>
          <Button variant="primary" isDisabled={marked.length === 0 || over} onPress={() => onAdd(marked)}>
            {t('picker.add', { n: marked.length })}
          </Button>
        </>
      }
    >
      <div className="fs-filters">
        <Select label={t('question.topic')} allLabel={t('common.all')} value={topic} onChange={filter(setTopic)} options={topics} />
        <SearchInput label={t('question.text')} placeholder={t('clientQuestions.search')} defaultValue={q} onSubmit={filter(setQ)} />
        <Button loading={markAll.isPending} isDisabled={!list.data?.total} onPress={() => markAll.mutate()}>
          {t('picker.all', { n: list.data?.total ?? 0 })}
        </Button>
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      {markAll.isError && <Alert tone="error" title={errorText(markAll.error, tryT)} />}
      {over && <Alert tone="error" title={t('picker.tooMany', { n: MAX_LIST_QUESTIONS })} />}
      <div className="ui-table-wrap">
        <Table aria-label={t('picker.title')} className="ui-table" data-busy={list.isFetching || undefined}>
          <TableHeader>
            <Column id="mark">{t('picker.mark')}</Column>
            <Column id="text" isRowHeader>
              {t('question.text')}
            </Column>
            <Column id="topic">{t('question.topic')}</Column>
          </TableHeader>
          <TableBody
            items={list.data?.items ?? []}
            // Строка зависит не только от своего элемента, но и от отметок.
            dependencies={[marked, inList]}
            renderEmptyState={() => <div className="ui-table__empty">{list.isPending ? t('common.loading') : t('question.empty')}</div>}
          >
            {({ question: x }) => (
              <Row id={x.id}>
                <Cell>
                  <CheckboxInput
                    label={String(x.id)}
                    value={inList.includes(x.id) || marked.includes(x.id)}
                    disabled={inList.includes(x.id)}
                    onChange={(on) => toggle(x.id, on)}
                  />
                </Cell>
                <Cell>
                  <span className="fs-clamp">{x.text ?? <span lang="kk">{x.text_kk}</span>}</span>
                </Cell>
                <Cell>
                  {x.topic_name}
                  <div className="ui-muted">{x.owner_name ?? t('topics.library')}</div>
                </Cell>
              </Row>
            )}
          </TableBody>
        </Table>
      </div>
      <Pagination page={page} pageSize={PAGE_SIZE} total={list.data?.total ?? 0} onChange={setPage} />
    </Modal>
  )
}
