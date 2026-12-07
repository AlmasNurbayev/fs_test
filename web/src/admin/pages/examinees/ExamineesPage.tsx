import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'
import { useLocation, useSearch } from 'wouter'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'

import { ClientPicker, type ClientChoice } from '../../components/ClientPicker'
import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Card, Tag } from '../../ui/Card'
import { SearchInput } from '../../ui/inputs'
import { Pagination } from '../../ui/Pagination'
import { GenerateModal } from './GenerateModal'

const LAST_CLIENT = 'fs.examinees.client'

type SortField = 'full_name' | 'login' | 'created_at' | 'client'
type Sort = SortField | `-${SortField}`

function parseChoice(v: string | null): ClientChoice | undefined {
  if (v === 'all') return 'all'
  const n = Number(v)
  return Number.isInteger(n) && n > 0 ? n : undefined
}

/**
 * Сотрудники клиентов (FR-CL-4): отдельная страница на всю ширину — их много. Вверху —
 * клиент или «все клиенты»; выбор хранится в адресе (`?client=`) и запоминается.
 */
export default function ExamineesPage() {
  const { t } = useI18n()
  const [, navigate] = useLocation()
  const fromUrl = parseChoice(new URLSearchParams(useSearch()).get('client'))
  const choice = fromUrl ?? parseChoice(localStorage.getItem(LAST_CLIENT)) ?? 'all'
  useEffect(() => {
    if (fromUrl === undefined) navigate(`/examinees?client=${choice}`, { replace: true })
  }, [choice, fromUrl, navigate])

  const choose = (v: ClientChoice) => {
    localStorage.setItem(LAST_CLIENT, String(v))
    navigate(`/examinees?client=${v}`)
  }

  return (
    <>
      <Card title={t('examinees.title')}>
        <ClientPicker value={choice} onChange={choose} allowAll />
      </Card>
      <ExamineesTable key={choice} choice={choice} />
    </>
  )
}

function ExamineesTable({ choice }: { choice: ClientChoice }) {
  const { t, tryT } = useI18n()
  const [q, setQ] = useState('')
  const [sort, setSort] = useState<Sort>('full_name')
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const [adding, setAdding] = useState(false)
  const all = choice === 'all'
  const list = useQuery({
    queryKey: ['examinees', choice, { q, sort, page, pageSize }],
    queryFn: () => {
      const query = { q: q || undefined, sort, limit: pageSize, offset: (page - 1) * pageSize }
      return all
        ? unwrap(api.GET('/examinees', { params: { query } }))
        : unwrap(api.GET('/clients/{clientId}/examinees', { params: { path: { clientId: choice }, query } }))
    },
    placeholderData: keepPreviousData,
  })
  // У клиента в архиве сотрудников не заводят (FR-ARC-1); данные клиента уже в кеше выбора.
  const client = useQuery({
    queryKey: ['clients', choice],
    queryFn: () => unwrap(api.GET('/clients/{clientId}', { params: { path: { clientId: choice === 'all' ? 0 : choice } } })),
    enabled: !all,
  })
  const archived = !all && client.data?.is_active === false

  return (
    <Card
      title={t('examinees.listTitle', { total: list.data?.total ?? 0 })}
      extra={
        all || archived ? (
          <span className="ui-muted">{all ? t('examinees.addHint') : t('examinees.clientArchived')}</span>
        ) : (
          <Button variant="primary" onPress={() => setAdding(true)}>
            {t('examinees.add')}
          </Button>
        )
      }
    >
      <div className="fs-filters">
        <SearchInput
          label={t('common.search')}
          placeholder={t('examinees.search')}
          onSubmit={(v) => {
            setQ(v)
            setPage(1)
          }}
        />
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <div className="ui-table-wrap">
        <Table
          aria-label={t('examinees.title')}
          className="ui-table"
          data-busy={list.isFetching || undefined}
          sortDescriptor={
            sort.startsWith('-') ? { column: sort.slice(1), direction: 'descending' } : { column: sort, direction: 'ascending' }
          }
          onSortChange={(d) => {
            setSort(d.direction === 'descending' ? `-${d.column as SortField}` : (d.column as SortField))
            setPage(1)
          }}
        >
          <TableHeader>
            <Column id="full_name" isRowHeader allowsSorting>
              {t('examinee.fullName')}
            </Column>
            <Column id="login" allowsSorting>
              {t('examinee.login')}
            </Column>
            {all && (
              <Column id="client" allowsSorting>
                {t('examinee.client')}
              </Column>
            )}
            <Column id="position">{t('examinee.position')}</Column>
            <Column id="department">{t('examinee.department')}</Column>
            <Column id="personnel_no">{t('examinee.personnelNoShort')}</Column>
            <Column id="status">{t('examinee.status')}</Column>
            <Column id="last_login">{t('users.col.lastLogin')}</Column>
          </TableHeader>
          <TableBody
            items={list.data?.items ?? []}
            renderEmptyState={() => <div className="ui-table__empty">{list.isPending ? t('common.loading') : t('examinees.empty')}</div>}
          >
            {(x) => (
              <Row id={x.id} href={`/examinees/${x.id}`}>
                <Cell>{x.full_name}</Cell>
                <Cell>{x.login}</Cell>
                {all && <Cell>{x.client_name}</Cell>}
                <Cell>{x.position ?? '—'}</Cell>
                <Cell>{x.department ?? '—'}</Cell>
                <Cell>{x.personnel_no ?? '—'}</Cell>
                <Cell>{x.is_active ? <Tag tone="success">{t('users.active')}</Tag> : <Tag tone="error">{t('users.blocked')}</Tag>}</Cell>
                <Cell>{formatDateTime(x.last_login_at)}</Cell>
              </Row>
            )}
          </TableBody>
        </Table>
      </div>
      <Pagination
        page={page}
        pageSize={pageSize}
        total={list.data?.total ?? 0}
        onChange={setPage}
        onPageSizeChange={(n) => {
          setPageSize(n)
          setPage(1)
        }}
      />
      {adding && !all && <GenerateModal clientId={choice} onClose={() => setAdding(false)} />}
    </Card>
  )
}
