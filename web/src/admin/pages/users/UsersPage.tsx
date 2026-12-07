import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'

import { api, unwrap, type Role } from '@shared/api'
import { errorText } from '@shared/i18n/errors'
import { formatDateTime } from '@shared/format'

import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Alert, Card, Tag } from '../../ui/Card'
import { SearchInput, Select } from '../../ui/inputs'
import { Pagination } from '../../ui/Pagination'
import { CreateUserModal } from './CreateUserModal'
import { roleOptions } from './roleOptions'
import { RoleTags } from './roles'


/** Пользователи и роли (FR-AU-5): серверные поиск, фильтры и пагинация (NFR-P-5). */
export default function UsersPage() {
  const { t, tryT } = useI18n()
  const [q, setQ] = useState('')
  const [role, setRole] = useState<Role | undefined>()
  const [status, setStatus] = useState<'active' | 'blocked' | undefined>()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const [creating, setCreating] = useState(false)

  const list = useQuery({
    queryKey: ['users', { q, role, status, page, pageSize }],
    queryFn: () =>
      unwrap(
        api.GET('/users', {
          params: {
            query: {
              q: q || undefined,
              role,
              is_active: status === undefined ? undefined : status === 'active',
              limit: pageSize,
              offset: (page - 1) * pageSize,
            },
          },
        }),
      ),
    placeholderData: keepPreviousData,
  })
  // Новый фильтр — снова с первой страницы.
  const filter = <V,>(set: (v: V) => void) => (v: V) => {
    set(v)
    setPage(1)
  }

  return (
    <Card
      title={t('users.title')}
      extra={
        <Button variant="primary" onPress={() => setCreating(true)}>
          {t('users.create')}
        </Button>
      }
    >
      <div className="fs-filters">
        <SearchInput label={t('common.search')} placeholder={t('users.search')} onSubmit={filter(setQ)} />
        <Select<Role> label={t('users.filterRole')} allLabel={t('common.all')} value={role} onChange={filter(setRole)} options={roleOptions(tryT)} />
        <Select<'active' | 'blocked'>
          label={t('users.filterStatus')}
          allLabel={t('common.all')}
          value={status}
          onChange={filter(setStatus)}
          options={[
            { value: 'active', label: t('users.statusActive') },
            { value: 'blocked', label: t('users.statusBlocked') },
          ]}
        />
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <div className="ui-table-wrap">
        <Table aria-label={t('users.title')} className="ui-table" data-busy={list.isFetching || undefined}>
          <TableHeader>
            <Column isRowHeader>{t('users.col.login')}</Column>
            <Column>{t('users.col.fullName')}</Column>
            <Column>{t('users.col.email')}</Column>
            <Column>{t('users.col.roles')}</Column>
            <Column>{t('users.col.status')}</Column>
            <Column>{t('users.col.lastLogin')}</Column>
          </TableHeader>
          <TableBody
            items={list.data?.items ?? []}
            renderEmptyState={() => <div className="ui-table__empty">{list.isPending ? t('common.loading') : t('users.empty')}</div>}
          >
            {(u) => (
              // Строка — ссылка на карточку: Enter, щелчок, Ctrl+щелчок — в новой вкладке.
              <Row id={u.id} href={`/users/${u.id}`}>
                <Cell>{u.login}</Cell>
                <Cell>{u.full_name}</Cell>
                <Cell>{u.email ?? '—'}</Cell>
                <Cell>
                  <RoleTags roles={u.roles} />
                </Cell>
                <Cell>
                  {u.is_active ? <Tag tone="success">{t('users.active')}</Tag> : <Tag tone="error">{t('users.blocked')}</Tag>}
                  {u.must_change_password && <div className="ui-muted">{t('users.mustChange')}</div>}
                </Cell>
                <Cell>{formatDateTime(u.last_login_at)}</Cell>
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
      <CreateUserModal open={creating} onClose={() => setCreating(false)} />
    </Card>
  )
}
