import { Button, Popconfirm, Table, Tag } from 'antd'

import type { Session } from '@fs/shared/api'
import { describeUserAgent, formatDateTime } from '@fs/shared/format'

import { useI18n } from '../i18n'

/** Список активных сессий (FR-AU-7). Текущую сессию завершает только выход. */
export function SessionsTable({ items, loading, onRevoke, revoking }: {
  items: Session[]
  loading: boolean
  onRevoke: (id: number) => void
  revoking?: number | null
}) {
  const { t } = useI18n()
  return (
    <Table<Session>
      rowKey="id"
      size="small"
      loading={loading}
      dataSource={items}
      pagination={false}
      locale={{ emptyText: t('sessions.empty') }}
      columns={[
        {
          title: t('sessions.col.device'),
          render: (_, s) => (
            <>
              {describeUserAgent(s.user_agent)} {s.current && <Tag color="blue">{t('sessions.current')}</Tag>}
            </>
          ),
        },
        { title: t('sessions.col.method'), render: (_, s) => t(s.method === 'link' ? 'sessions.method.link' : 'sessions.method.password') },
        { title: t('sessions.col.ip'), dataIndex: 'ip', render: (ip: string | null) => ip ?? '—' },
        { title: t('sessions.col.created'), dataIndex: 'created_at', render: (v: string) => formatDateTime(v) },
        { title: t('sessions.col.lastSeen'), dataIndex: 'last_seen_at', render: (v: string) => formatDateTime(v) },
        {
          key: 'actions',
          align: 'right',
          render: (_, s) =>
            !s.current && (
              <Popconfirm title={t('sessions.revokeConfirm')} okText={t('common.yes')} cancelText={t('common.no')} onConfirm={() => onRevoke(s.id)}>
                <Button size="small" danger loading={revoking === s.id}>
                  {t('sessions.revoke')}
                </Button>
              </Popconfirm>
            ),
        },
      ]}
    />
  )
}
