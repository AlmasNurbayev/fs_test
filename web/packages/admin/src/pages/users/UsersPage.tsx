import { PlusOutlined } from '@ant-design/icons'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { Alert, Button, Card, Flex, Input, Select, Table, Tag, Typography } from 'antd'
import { useState } from 'react'
import { Link, useLocation } from 'wouter'

import { api, unwrap, type Role, type User } from '@fs/shared/api'
import { errorText } from '@fs/shared/errors'
import { formatDateTime } from '@fs/shared/format'

import { useI18n } from '../../i18n'
import { CreateUserModal } from './CreateUserModal'
import { roleOptions } from './roleOptions'
import { RoleTags } from './roles'

const PAGE_SIZE = 50

/** Пользователи и роли (FR-AU-5): серверные поиск, фильтры и пагинация (NFR-P-5). */
export default function UsersPage() {
  const { t, tryT } = useI18n()
  const [, navigate] = useLocation()
  const [q, setQ] = useState('')
  const [role, setRole] = useState<Role | undefined>()
  const [active, setActive] = useState<boolean | undefined>()
  const [page, setPage] = useState(1)
  const [creating, setCreating] = useState(false)

  const list = useQuery({
    queryKey: ['users', { q, role, active, page }],
    queryFn: () =>
      unwrap(
        api.GET('/users', {
          params: { query: { q: q || undefined, role, is_active: active, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE } },
        }),
      ),
    placeholderData: keepPreviousData,
  })

  return (
    <Card
      title={t('users.title')}
      extra={
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreating(true)}>
          {t('users.create')}
        </Button>
      }
    >
      <Flex gap="small" wrap className="fs-filters">
        <Input.Search
          allowClear
          placeholder={t('users.search')}
          aria-label={t('common.search')}
          className="fs-filters__search"
          onSearch={(v) => {
            setQ(v.trim())
            setPage(1)
          }}
        />
        <Select<Role>
          allowClear
          placeholder={t('users.filterRole')}
          aria-label={t('users.filterRole')}
          className="fs-filters__select"
          value={role}
          options={roleOptions(tryT, true)}
          onChange={(v) => {
            setRole(v)
            setPage(1)
          }}
        />
        <Select<'active' | 'blocked'>
          allowClear
          placeholder={t('users.filterStatus')}
          aria-label={t('users.filterStatus')}
          className="fs-filters__select"
          value={active === undefined ? undefined : active ? 'active' : 'blocked'}
          options={[
            { value: 'active', label: t('users.statusActive') },
            { value: 'blocked', label: t('users.statusBlocked') },
          ]}
          onChange={(v) => {
            setActive(v === undefined ? undefined : v === 'active')
            setPage(1)
          }}
        />
      </Flex>
      {list.isError && <Alert type="error" showIcon title={errorText(list.error, tryT)} className="fs-form-alert" />}
      <Table<User>
        rowKey="id"
        loading={list.isFetching}
        dataSource={list.data?.items ?? []}
        onRow={(u) => ({ onClick: () => navigate(`/users/${u.id}`), className: 'fs-row-link' })}
        pagination={{
          current: page,
          pageSize: PAGE_SIZE,
          total: list.data?.total ?? 0,
          showSizeChanger: false,
          showTotal: (total) => t('users.total', { total }),
          onChange: setPage,
        }}
        columns={[
          { title: t('users.col.login'), dataIndex: 'login', render: (v: string, u) => <Link href={`/users/${u.id}`}>{v}</Link> },
          { title: t('users.col.fullName'), dataIndex: 'full_name' },
          { title: t('users.col.email'), dataIndex: 'email', render: (v: string | null) => v ?? '—' },
          { title: t('users.col.roles'), dataIndex: 'roles', render: (roles: Role[]) => <RoleTags roles={roles} /> },
          {
            title: t('users.col.status'),
            render: (_, u) => (
              <Flex vertical gap={2} align="start">
                {u.is_active ? <Tag color="green">{t('users.active')}</Tag> : <Tag color="red">{t('users.blocked')}</Tag>}
                {u.must_change_password && <Typography.Text type="secondary">{t('users.mustChange')}</Typography.Text>}
              </Flex>
            ),
          },
          { title: t('users.col.lastLogin'), dataIndex: 'last_login_at', render: (v: string | null) => formatDateTime(v) },
        ]}
      />
      <CreateUserModal open={creating} onClose={() => setCreating(false)} />
    </Card>
  )
}
