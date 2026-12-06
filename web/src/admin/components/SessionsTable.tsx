import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'

import type { Session } from '@shared/api'
import { describeUserAgent, formatDateTime } from '@shared/format'

import { useI18n } from '../i18n'
import { Tag } from '../ui/Card'
import { ConfirmButton } from '../ui/overlays'

/** Список активных сессий (FR-AU-7). Текущую сессию завершает только выход. */
export function SessionsTable({ label, items, loading, onRevoke, revoking }: {
  label: string
  items: Session[]
  loading: boolean
  onRevoke: (id: number) => void
  revoking?: number | null
}) {
  const { t } = useI18n()
  return (
    <div className="ui-table-wrap">
      <Table aria-label={label} className="ui-table" data-busy={loading || undefined}>
        <TableHeader>
          <Column isRowHeader>{t('sessions.col.device')}</Column>
          <Column>{t('sessions.col.method')}</Column>
          <Column>{t('sessions.col.ip')}</Column>
          <Column>{t('sessions.col.created')}</Column>
          <Column>{t('sessions.col.lastSeen')}</Column>
          <Column>
            <span className="visually-hidden">{t('common.actions')}</span>
          </Column>
        </TableHeader>
        <TableBody
          items={items}
          renderEmptyState={() => <div className="ui-table__empty">{loading ? t('common.loading') : t('sessions.empty')}</div>}
        >
          {(s) => (
            <Row id={s.id}>
              <Cell>
                {describeUserAgent(s.user_agent)} {s.current && <Tag tone="accent">{t('sessions.current')}</Tag>}
              </Cell>
              <Cell>{t(s.method === 'link' ? 'sessions.method.link' : 'sessions.method.password')}</Cell>
              <Cell>{s.ip ?? '—'}</Cell>
              <Cell>{formatDateTime(s.created_at)}</Cell>
              <Cell>{formatDateTime(s.last_seen_at)}</Cell>
              <Cell className="ui-table__actions">
                {!s.current && (
                  <ConfirmButton size="sm" question={t('sessions.revokeConfirm')} onConfirm={() => onRevoke(s.id)} loading={revoking === s.id}>
                    {t('sessions.revoke')}
                  </ConfirmButton>
                )}
              </Cell>
            </Row>
          )}
        </TableBody>
      </Table>
    </div>
  )
}
