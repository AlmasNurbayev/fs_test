import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'
import { useForm } from 'react-hook-form'
import { Link, useLocation, useSearch } from 'wouter'

import { api, can, isApiError, unwrap, type Topic, type TopicCard } from '@shared/api'
import { errorText, fieldText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'
import { textOrNull, topicSchema, type TopicForm } from '@shared/schemas'
import { useMe } from '@shared/session'

import { SwitchField, TextAreaField, TextField } from '../../form/fields'
import { applyServerErrors } from '../../form/serverErrors'
import { useI18n } from '../../i18n'
import { Button, Loading } from '../../ui/Button'
import { Alert, Card, Result, Tag } from '../../ui/Card'
import { Select } from '../../ui/inputs'
import { ConfirmButton } from '../../ui/overlays'
import { Tabs } from '../../ui/Tabs'
import { toast } from '../../ui/toast'
import { QuestionList } from '../questions/QuestionList'
import { buildTree, subtreeIds } from './tree'
import { NameKk } from './NameKk'
import { TopicCreateModal } from './TopicCreateModal'
import { fetchTopicsTree, ownerParam, topicsTreeKey } from './topicsApi'

/**
 * Карточка темы (FR-PT-1a, FR-PT-3, FR-PT-4) на трёх вкладках: основные данные (правка,
 * перенос, архив, удаление), подтемы и вопросы по версиям ПО.
 */
export default function TopicPage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const tab = new URLSearchParams(useSearch()).get('tab') ?? undefined
  const card = useQuery({
    queryKey: ['topics', id],
    queryFn: () => unwrap(api.GET('/topics/{topicId}', { params: { path: { topicId: id } } })),
  })
  const owner = ownerParam(card.data?.topic.owner_client_id ?? null)
  const tree = useQuery({
    queryKey: topicsTreeKey(owner),
    queryFn: () => fetchTopicsTree(owner),
    enabled: card.isSuccess,
  })
  const toList = (
    <Link href={`/topics?owner=${owner}`} className="ui-link">
      {t('topic.toTree')}
    </Link>
  )

  if (card.isLoading) return <Loading label={t('common.loading')} />
  if (card.isError || !card.data) return <Result title={errorText(card.error, tryT)} actions={toList} />
  const c = card.data
  const topic = c.topic
  const manage = can(me, 'catalog.manage')
  const items = tree.data?.items ?? []
  const children = items.filter((x) => x.parent_id === topic.id)
  const branchActive = topic.is_active && !c.archived_by_parent

  const main = (
    <>
      <p className="ui-muted">
        <Breadcrumbs card={c} /> · {t('topic.code', { id: topic.id })} · {t('topic.createdAt', { at: formatDateTime(topic.created_at) })} ·{' '}
        {!topic.is_active ? (
          <Tag>{t('topics.archived')}</Tag>
        ) : c.archived_by_parent ? (
          <Tag>{t('topics.archivedByParent')}</Tag>
        ) : (
          <Tag tone="success">{t('topics.active')}</Tag>
        )}
      </p>
      {c.archived_by_parent && <Alert tone="info" title={t('topic.archivedByParentHint')} />}
      {manage ? (
        <EditTopicForm key={topic.updated_at} topic={topic} items={items} />
      ) : (
        <dl className="fs-details">
          <div>
            <dt>{t('topic.nameKk')}</dt>
            <dd lang="kk">{topic.name_kk ?? '—'}</dd>
          </div>
          <div>
            <dt>{t('topic.description')}</dt>
            <dd>{topic.description ?? '—'}</dd>
          </div>
        </dl>
      )}
      {manage && <DeleteTopic topic={topic} />}
    </>
  )

  // Список вопросов с правильными ответами — только по questions.manage; остальным — количество.
  const questions = (
    <>
      {can(me, 'questions.manage') && <QuestionList topic={{ id: topic.id, canCreate: branchActive }} />}
      <Counts card={c} />
    </>
  )

  return (
    <Card title={t('topic.title', { name: topic.name })} extra={toList}>
      {/* key: при переходе к другой теме — снова первая вкладка и чистые формы. */}
      <Tabs
        key={topic.id}
        label={t('topic.tabs')}
        defaultId={tab}
        items={[
          { id: 'main', title: t('topic.tabMain'), content: main },
          { id: 'children', title: t('topic.children'), content: <Subtopics topic={topic} items={children} canCreate={manage && branchActive} /> },
          { id: 'questions', title: t('topic.tabQuestions'), content: questions },
        ]}
      />
    </Card>
  )
}

/** Владелец и темы выше — ссылками. */
function Breadcrumbs({ card: c }: { card: TopicCard }) {
  const { t } = useI18n()
  const owner = ownerParam(c.topic.owner_client_id)
  return (
    <>
      <Link href={`/topics?owner=${owner}`} className="ui-link">
        {c.topic.owner_name ? t('topic.ownerClient', { name: c.topic.owner_name }) : t('topics.library')}
      </Link>
      {c.path.map((p) => (
        <span key={p.id}>
          {' › '}
          <Link href={`/topics/${p.id}`} className="ui-link">
            {p.name}
          </Link>
        </span>
      ))}
    </>
  )
}

/** Правка, перенос внутри владельца и архивация (решение 72). */
function EditTopicForm({ topic, items }: { topic: Topic; items: Topic[] }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [parent, setParent] = useState(topic.parent_id === null ? undefined : String(topic.parent_id))
  const { control, handleSubmit, setError } = useForm<TopicForm>({
    resolver: zodResolver(topicSchema),
    defaultValues: { name: topic.name, name_kk: topic.name_kk ?? '', description: topic.description ?? '', is_active: topic.is_active },
  })
  // Новым родителем не может быть сама тема и её подтемы; архивные помечены — сервер их отклонит.
  const excluded = subtreeIds(items, topic.id)
  const parentOptions = buildTree(items)
    .filter((r) => !excluded.has(r.topic.id))
    .map((r) => ({
      value: String(r.topic.id),
      label: `${'· '.repeat(r.depth)}${r.topic.name}${!r.topic.is_active || r.archivedByParent ? ` (${t('topics.archived').toLowerCase()})` : ''}`,
    }))

  const save = useMutation({
    mutationFn: (v: TopicForm) =>
      unwrap(
        api.PUT('/topics/{topicId}', {
          params: { path: { topicId: topic.id } },
          body: {
            parent_id: parent === undefined ? null : Number(parent),
            name: v.name,
            name_kk: textOrNull(v.name_kk),
            description: textOrNull(v.description),
            is_active: v.is_active,
          },
        }),
      ),
    onSuccess: async (saved) => {
      await qc.invalidateQueries({ queryKey: ['topics'] })
      if (saved.is_active === topic.is_active) toast.success(t('common.saved'))
      else toast.success(saved.is_active ? t('topic.restored') : t('topic.archivedDone'))
    },
    onError: (err) => {
      applyServerErrors(err, setError, ['name', 'name_kk', 'description'], tryT)
      if (isApiError(err, 'already_exists')) setError('name', { type: 'server', message: t('topic.nameTaken') })
    },
  })
  const parentError = isApiError(save.error, 'validation_failed') ? save.error.fields.parent_id : undefined
  const showAlert = save.isError && !isApiError(save.error, 'validation_failed') && !isApiError(save.error, 'already_exists')

  return (
    <form noValidate onSubmit={handleSubmit((v) => save.mutate(v))} className="fs-narrow-form">
      <TextField control={control} name="name" label={t('topic.name')} hint={t('topic.nameHint')} autoComplete="off" required />
      <TextField control={control} name="name_kk" label={t('topic.nameKk')} hint={t('topic.nameKkHint')} autoComplete="off" />
      <TextAreaField control={control} name="description" label={t('topic.description')} rows={3} />
      <Select label={t('topic.parent')} allLabel={t('topic.parentRoot')} value={parent} onChange={setParent} options={parentOptions} />
      {parentError && <Alert tone="error" title={fieldText(parentError, tryT)} />}
      <SwitchField control={control} name="is_active" label={t('topic.active')} hint={t('topic.activeHint')} />
      {showAlert && <Alert tone="error" title={errorText(save.error, tryT)} />}
      <Button variant="primary" type="submit" loading={save.isPending}>
        {t('common.save')}
      </Button>
    </form>
  )
}

function Subtopics({ topic, items, canCreate }: { topic: Topic; items: Topic[]; canCreate: boolean }) {
  const { t } = useI18n()
  const [creating, setCreating] = useState(false)
  return (
    <>
      {canCreate && (
        <div className="fs-filters">
          <Button onPress={() => setCreating(true)}>{t('topic.addChild')}</Button>
        </div>
      )}
      {items.length === 0 ? (
        <p className="ui-muted">{t('topic.noChildren')}</p>
      ) : (
        <ul className="fs-tree">
          {items.map((x) => (
            <li key={x.id} className="fs-tree__row" data-depth={0}>
              <Link href={`/topics/${x.id}`} className="ui-link">
                {x.name}
              </Link>
              <NameKk name={x.name_kk} />
              {!x.is_active && <Tag>{t('topics.archived')}</Tag>}
              <span className="ui-muted fs-tree__counts">
                {t('topics.counts', { active: x.questions_active, total: x.questions_total })}
              </span>
            </li>
          ))}
        </ul>
      )}
      {creating && <TopicCreateModal clientId={topic.owner_client_id} parent={topic} onClose={() => setCreating(false)} />}
    </>
  )
}

/** Вопросы самой темы по версиям ПО (FR-PT-3): границы диапазона включительные. */
function Counts({ card: c }: { card: TopicCard }) {
  const { t } = useI18n()
  return (
    <>
      <h3 className="fs-subtitle">{t('topic.countsTitle')}</h3>
      <p className="ui-muted">
        {t('topics.counts', { active: c.topic.questions_active, total: c.topic.questions_total })} ·{' '}
        {t('topic.noSoftware', { active: c.no_software.questions_active, total: c.no_software.questions_total })}
      </p>
      <p className="ui-muted">{t('topic.versionsHint')}</p>
      <div className="ui-table-wrap">
        <Table aria-label={t('topic.countsTitle')} className="ui-table">
          <TableHeader>
            <Column id="version" isRowHeader>
              {t('topic.version')}
            </Column>
            <Column id="active">{t('topic.activeCount')}</Column>
            <Column id="total">{t('topic.totalCount')}</Column>
          </TableHeader>
          <TableBody items={c.versions.map((v) => ({ ...v, id: v.version_id }))} renderEmptyState={() => <div className="ui-table__empty">{t('topic.noVersions')}</div>}>
            {(v) => (
              <Row id={v.id}>
                <Cell>
                  {v.software_short_name} {v.label}
                </Cell>
                <Cell>{v.questions_active}</Cell>
                <Cell>{v.questions_total}</Cell>
              </Row>
            )}
          </TableBody>
        </Table>
      </div>
    </>
  )
}

/** Удаление темы без подтем, вопросов и ссылок; иначе — только архив (FR-PT-4). */
function DeleteTopic({ topic }: { topic: Topic }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const remove = useMutation({
    mutationFn: () => unwrap(api.DELETE('/topics/{topicId}', { params: { path: { topicId: topic.id } } })),
    onSuccess: async () => {
      qc.removeQueries({ queryKey: ['topics', topic.id] })
      await qc.invalidateQueries({ queryKey: ['topics'] })
      toast.success(t('topic.deleted'))
      navigate(topic.parent_id === null ? `/topics?owner=${ownerParam(topic.owner_client_id)}` : `/topics/${topic.parent_id}`)
    },
    onError: (err: unknown) => toast.error(errorText(err, tryT)),
  })
  return (
    <div className="fs-section">
      <p className="ui-muted">{t('topic.deleteHint')}</p>
      <ConfirmButton question={t('topic.deleteConfirm')} onConfirm={() => remove.mutate()} loading={remove.isPending}>
        {t('topic.delete')}
      </ConfirmButton>
    </div>
  )
}
