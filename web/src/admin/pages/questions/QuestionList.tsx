import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import {
  Cell,
  Checkbox,
  Column,
  Link as AriaLink,
  Row,
  Table,
  TableBody,
  TableHeader,
  type Selection,
} from 'react-aria-components'
import { useLocation, useSearch } from 'wouter'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { ClientPicker } from '../../components/ClientPicker'
import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Tag } from '../../ui/Card'
import { SearchInput, Select, SwitchInput } from '../../ui/inputs'
import { Pagination } from '../../ui/Pagination'
import { ownerParam } from '../topics/topicsApi'
import { QuestionBulkActions } from './QuestionBulkActions'
import { versionRange } from './questionForm'
import { apiQuery, filtersToSearch, parseFilters, type QuestionFilters } from './questionFilters'
import { useTopicTree } from './questionRefs'

type Patch = (patch: Partial<QuestionFilters>) => void

/**
 * Список вопросов с фильтрами, поиском и массовыми действиями (FR-Q-5, NFR-P-5). Без topic —
 * весь банк, с ним — вопросы темы в её карточке.
 */
export function QuestionList({ topic }: { topic?: { id: number; canCreate: boolean } }) {
  const { t, tryT } = useI18n()
  const [location, navigate] = useLocation()
  const filters = parseFilters(useSearch())
  const query = apiQuery(filters, topic?.id)
  // Новый фильтр или сортировка — снова с первой страницы.
  const change: Patch = (patch) => {
    const search = filtersToSearch({ ...filters, page: 1, ...patch }, topic ? { tab: 'questions' } : {})
    navigate(search ? `${location}?${search}` : location, { replace: true })
  }

  const list = useQuery({
    queryKey: ['questions', 'list', query],
    queryFn: () => unwrap(api.GET('/questions', { params: { query } })),
    placeholderData: keepPreviousData,
  })
  const items = list.data?.items ?? []

  // Отметки действуют только на тот список, где поставлены: при смене фильтра или страницы их нет.
  const listKey = JSON.stringify(query)
  const [marked, setMarked] = useState<{ list: string; ids: number[] }>({ list: listKey, ids: [] })
  const selected = marked.list === listKey ? items.filter((q) => marked.ids.includes(q.id)) : []
  const select = (ids: number[]) => setMarked({ list: listKey, ids })
  const onSelectionChange = (keys: Selection) => select(keys === 'all' ? items.map((q) => q.id) : [...keys].map(Number))

  const createIn = topic ? (topic.canCreate ? topic.id : undefined) : filters.topic
  // «Включая подтемы» — рядом с кнопкой, а не среди фильтров: те должны умещаться в одну строку.
  const withTopic = !!topic || filters.topic !== undefined
  // Выгрузка для повторного импорта — одной темы без подтем (FR-IMP-9).
  const exportTopic = topic?.id ?? filters.topic

  return (
    <>
      <Filters filters={filters} change={change} fixedTopic={!!topic} />
      {(createIn !== undefined || withTopic || !topic) && (
        <div className="fs-filters fs-list-actions">
          {createIn !== undefined && (
            <Button variant="primary" onPress={() => navigate(`/questions/new?topic=${createIn}`)}>
              {t('question.create')}
            </Button>
          )}
          {withTopic && (
            <SwitchInput label={t('question.subtopics')} value={filters.subtopics} onChange={(subtopics) => change({ subtopics })} />
          )}
          {exportTopic !== undefined ? (
            <a
              className="ui-button ui-button--md fs-list-actions__end"
              href={`/api/v1/topics/${exportTopic}/export`}
              download
              title={t('question.exportHint')}
            >
              {t('question.export')}
            </a>
          ) : (
            // Выгружается одна тема: пока она не выбрана, кнопка видна, но объясняет, что выбрать.
            <span className="fs-list-actions__end fs-export-pick">
              <span className="ui-muted">{t('question.exportPickTopic')}</span>
              <Button isDisabled>{t('question.export')}</Button>
            </span>
          )}
        </div>
      )}
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <QuestionBulkActions selected={selected} onSelect={select} />
      {list.isLoading ? (
        <Loading label={t('common.loading')} />
      ) : (
        <div className="ui-table-wrap">
          <Table
            aria-label={t('question.listTitle')}
            className="ui-table"
            data-busy={list.isFetching || undefined}
            selectionMode="multiple"
            selectedKeys={new Set(selected.map((q) => q.id))}
            onSelectionChange={onSelectionChange}
            sortDescriptor={{ column: 'id', direction: filters.sort === 'id' ? 'ascending' : 'descending' }}
            onSortChange={(d) => change({ sort: d.direction === 'ascending' ? 'id' : '-id' })}
          >
            <TableHeader>
              <Column id="mark">
                <Mark label={t('question.selectAll')} />
              </Column>
              <Column id="id" allowsSorting>
                №
              </Column>
              <Column id="text" isRowHeader>
                {t('question.text')}
              </Column>
              <Column id="topic">{t('question.topic')}</Column>
              <Column id="type">{t('question.type')}</Column>
              <Column id="software">{t('question.software')}</Column>
              <Column id="weight">{t('question.weight')}</Column>
              <Column id="status">{t('question.status')}</Column>
            </TableHeader>
            <TableBody items={items} renderEmptyState={() => <div className="ui-table__empty">{t('question.empty')}</div>}>
              {(q) => (
                <Row id={q.id}>
                  <Cell>
                    <Mark label={t('question.select', { id: q.id })} />
                  </Cell>
                  <Cell>{q.id}</Cell>
                  <Cell>
                    {/* Ссылка React Aria: нажатие по ней открывает вопрос и не ставит отметку. */}
                    <AriaLink href={`/questions/${q.id}`} className="ui-link fs-clamp">
                      {/* Вопрос без русского текста показывается по-казахски (FR-LANG-3). */}
                      {q.text ?? <span lang="kk">{q.text_kk}</span>}
                    </AriaLink>
                  </Cell>
                  <Cell>
                    {q.topic_name}
                    {!topic && <div className="ui-muted">{q.owner_name ?? t('topics.library')}</div>}
                  </Cell>
                  <Cell>{t(q.type === 'single' ? 'question.singleShort' : 'question.multiShort')}</Cell>
                  <Cell>{versionRange(q) ?? '—'}</Cell>
                  <Cell>{String(q.weight).replace('.', ',')}</Cell>
                  <Cell>
                    {q.is_active ? <Tag tone="success">{t('question.statusActive')}</Tag> : <Tag>{t('question.statusInactive')}</Tag>}
                    {q.first_used_at && <Tag tone="accent">{t('question.statusUsed')}</Tag>}
                    <Tag>{t(q.text_kk ? (q.text ? 'question.langBoth' : 'question.langKk') : 'question.langRuTag')}</Tag>
                  </Cell>
                </Row>
              )}
            </TableBody>
          </Table>
        </div>
      )}
      <Pagination
        page={filters.page}
        pageSize={filters.size}
        total={list.data?.total ?? 0}
        onChange={(page) => change({ page })}
        onPageSizeChange={(size) => change({ size })}
      />
    </>
  )
}

function Mark({ label }: { label: string }) {
  return (
    <Checkbox slot="selection" className="ui-checkbox" aria-label={label}>
      <span className="ui-checkbox__box" aria-hidden="true" />
    </Checkbox>
  )
}

function Filters({ filters: f, change, fixedTopic }: { filters: QuestionFilters; change: Patch; fixedTopic: boolean }) {
  const { t } = useI18n()
  const clientId = f.owner?.startsWith('client:') ? Number(f.owner.slice('client:'.length)) : undefined
  return (
    <div className="fs-question-filters">
      <SearchInput label={t('common.search')} placeholder={t('question.search')} defaultValue={f.q} onSubmit={(q) => change({ q })} />
      {!fixedTopic && (
        <div className="fs-filter-owner">
          <ClientPicker
            label={t('topics.owner')}
            value={clientId ?? (f.owner === 'org' ? 'org' : 'all')}
            // Тема принадлежит владельцу, поэтому со сменой владельца её выбор сбрасывается.
            onChange={(v) => change({ owner: v === 'all' ? undefined : ownerParam(v), topic: undefined })}
            allowAll
            allLabel={t('question.allOwners')}
            library={{ label: t('topics.library'), onSelect: () => change({ owner: 'org', topic: undefined }) }}
          />
        </div>
      )}
      {!fixedTopic && f.owner !== undefined && (
        <div className="fs-filter-topic">
          <TopicFilter ownerClientId={clientId ?? null} value={f.topic} onChange={(topic) => change({ topic })} />
        </div>
      )}
      <Select
        label={t('question.type')}
        allLabel={t('common.all')}
        value={f.type}
        onChange={(type) => change({ type })}
        options={[
          { value: 'single', label: t('question.singleShort') },
          { value: 'multi', label: t('question.multiShort') },
        ]}
      />
      <Select
        label={t('question.difficulty')}
        allLabel={t('common.all')}
        value={f.difficulty}
        onChange={(difficulty) => change({ difficulty })}
        options={[
          { value: '1', label: t('question.difficulty1') },
          { value: '2', label: t('question.difficulty2') },
          { value: '3', label: t('question.difficulty3') },
          { value: '0', label: t('question.difficultyNone') },
        ]}
      />
      <Select
        label={t('question.status')}
        allLabel={t('common.all')}
        value={f.active}
        onChange={(active) => change({ active })}
        options={[
          { value: 'yes', label: t('question.filterActive') },
          { value: 'no', label: t('question.filterInactive') },
        ]}
      />
      <Select
        label={t('question.filterUsed')}
        allLabel={t('common.all')}
        value={f.used}
        onChange={(used) => change({ used })}
        options={[
          { value: 'yes', label: t('question.usedYes') },
          { value: 'no', label: t('question.usedNo') },
        ]}
      />
      <Select
        label={t('question.filterImage')}
        allLabel={t('common.all')}
        value={f.image}
        onChange={(image) => change({ image })}
        options={[
          { value: 'yes', label: t('question.yes') },
          { value: 'no', label: t('question.no') },
        ]}
      />
      <Select
        label={t('question.filterLanguages')}
        allLabel={t('common.all')}
        value={f.lang}
        onChange={(lang) => change({ lang })}
        options={[
          { value: 'both', label: t('question.langBoth') },
          { value: 'ru', label: t('question.langRu') },
          { value: 'kk', label: t('question.langKk') },
        ]}
      />
    </div>
  )
}

function TopicFilter({ ownerClientId, value, onChange }: {
  ownerClientId: number | null
  value: number | undefined
  onChange: (id: number | undefined) => void
}) {
  const { t } = useI18n()
  const topics = useTopicTree(ownerClientId)
  return (
    <Select
      label={t('question.topic')}
      allLabel={t(topics.empty ? 'question.noTopics' : 'question.allTopics')}
      value={value === undefined ? undefined : String(value)}
      onChange={(v) => onChange(v === undefined ? undefined : Number(v))}
      options={topics.options}
    />
  )
}
