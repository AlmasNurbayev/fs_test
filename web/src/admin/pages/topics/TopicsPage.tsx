import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { Link, useLocation, useSearch } from 'wouter'

import { api, can, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { useMe } from '@shared/session'

import { ClientPicker } from '../../components/ClientPicker'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Card, Tag } from '../../ui/Card'
import { Select, SwitchInput } from '../../ui/inputs'
import { buildTree, visibleRow, type TreeRow } from './tree'
import { NameKk } from './NameKk'
import { TopicCreateModal } from './TopicCreateModal'
import { fetchTopicsTree, parseOwnerParam, topicsTreeKey, type OwnerParam } from './topicsApi'

const LAST_OWNER = 'fs.topics.owner'

/**
 * Темы банка (FR-PT-2): вверху — владелец (библиотека организатора или клиент), ниже — его
 * дерево тем с количеством вопросов (FR-PT-3). Владелец — в адресе (`?owner=`) и запоминается.
 */
export default function TopicsPage() {
  const { t } = useI18n()
  const [, navigate] = useLocation()
  const fromUrl = parseOwnerParam(new URLSearchParams(useSearch()).get('owner'))
  const owner = fromUrl ?? parseOwnerParam(localStorage.getItem(LAST_OWNER)) ?? 'org'
  useEffect(() => {
    if (fromUrl === undefined) navigate(`/topics?owner=${owner}`, { replace: true })
  }, [owner, fromUrl, navigate])
  const choose = (v: OwnerParam) => {
    localStorage.setItem(LAST_OWNER, v)
    navigate(`/topics?owner=${v}`)
  }
  const clientId = owner === 'org' ? null : Number(owner.slice('client:'.length))

  return (
    <>
      <Card title={t('topics.title')}>
        <ClientPicker
          label={t('topics.owner')}
          value={clientId ?? 'all'}
          onChange={(v) => choose(v === 'all' ? 'org' : `client:${v}`)}
          allowAll
          allLabel={t('topics.library')}
        />
      </Card>
      <TopicsTree key={owner} owner={owner} clientId={clientId} />
    </>
  )
}

function TopicsTree({ owner, clientId }: { owner: OwnerParam; clientId: number | null }) {
  const { t, tryT } = useI18n()
  const me = useMe().data
  const [softwareId, setSoftwareId] = useState<number | undefined>(undefined)
  const [showArchived, setShowArchived] = useState(false)
  const [creating, setCreating] = useState(false)
  const tree = useQuery({
    queryKey: topicsTreeKey(owner, softwareId),
    queryFn: () => fetchTopicsTree(owner, softwareId),
    placeholderData: keepPreviousData,
  })
  const software = useQuery({
    queryKey: ['software', { status: 'active', picker: true }],
    queryFn: () => unwrap(api.GET('/software', { params: { query: { is_active: true, limit: 200 } } })),
  })
  const rows = buildTree(tree.data?.items ?? []).filter(
    // С фильтром по ПО — только ветки, где есть вопросы этого ПО (FR-PT-2).
    (r) => visibleRow(r, showArchived) && (softwareId === undefined || r.subtreeTotal > 0),
  )

  return (
    <Card
      title={t('topics.treeTitle')}
      extra={
        can(me, 'catalog.manage') && (
          <Button variant="primary" onPress={() => setCreating(true)}>
            {t('topics.create')}
          </Button>
        )
      }
    >
      <div className="fs-filters">
        <Select
          label={t('topics.software')}
          allLabel={t('topics.softwareAll')}
          value={softwareId === undefined ? undefined : String(softwareId)}
          onChange={(v) => setSoftwareId(v === undefined ? undefined : Number(v))}
          options={(software.data?.items ?? []).map((s) => ({ value: String(s.id), label: s.short_name }))}
        />
        <SwitchInput label={t('topics.showArchived')} value={showArchived} onChange={setShowArchived} />
      </div>
      {tree.isError && <Alert tone="error" title={errorText(tree.error, tryT)} />}
      {tree.isPending ? (
        <p className="ui-muted">{t('common.loading')}</p>
      ) : rows.length === 0 ? (
        <p className="ui-muted">{t('topics.empty')}</p>
      ) : (
        <ul className="fs-tree" aria-label={t('topics.treeTitle')} data-busy={tree.isFetching || undefined}>
          {rows.map((r) => (
            <TreeItem key={r.topic.id} row={r} />
          ))}
        </ul>
      )}
      <p className="ui-muted">{t('topics.countsHint')}</p>
      {creating && <TopicCreateModal clientId={clientId} onClose={() => setCreating(false)} />}
    </Card>
  )
}

function TreeItem({ row: r }: { row: TreeRow }) {
  const { t } = useI18n()
  return (
    <li className="fs-tree__row" data-depth={Math.min(r.depth, 8)}>
      <Link href={`/topics/${r.topic.id}`} className="ui-link">
        {r.topic.name}
      </Link>
      <NameKk name={r.topic.name_kk} />
      <span className="ui-muted">#{r.topic.id}</span>
      {!r.topic.is_active && <Tag>{t('topics.archived')}</Tag>}
      {r.topic.is_active && r.archivedByParent && <Tag>{t('topics.archivedByParent')}</Tag>}
      <span className="ui-muted fs-tree__counts">
        {t('topics.counts', { active: r.topic.questions_active, total: r.topic.questions_total })}
        {r.subtreeTotal !== r.topic.questions_total &&
          ` · ${t('topics.countsSubtree', { active: r.subtreeActive, total: r.subtreeTotal })}`}
      </span>
    </li>
  )
}
