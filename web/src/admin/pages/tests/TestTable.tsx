import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'

import type { TestSummary } from '@shared/api'
import { formatDateTime } from '@shared/format'

import { useI18n } from '../../i18n'
import { TestStatus } from './TestStatus'

/** Таблица тестирований; withProject — с клиентом и проектом (общий список). */
export function TestTable({ items, loading, busy, withProject }: {
  items: TestSummary[]
  loading: boolean
  busy: boolean
  withProject?: boolean
}) {
  const { t } = useI18n()
  const columns = [
    { id: 'name', label: t('tests.col.name') },
    ...(withProject
      ? [
          { id: 'client', label: t('tests.col.client') },
          { id: 'project', label: t('tests.col.project') },
        ]
      : []),
    { id: 'status', label: t('tests.col.status') },
    { id: 'languages', label: t('tests.col.languages') },
    { id: 'questions', label: t('tests.col.questions') },
    { id: 'updated_at', label: t('tests.col.updated') },
  ]
  const cell = (x: TestSummary, column: string) => {
    switch (column) {
      case 'name':
        return x.name ?? <span lang="kk">{x.name_kk}</span>
      case 'client':
        return x.client_name
      case 'project':
        return x.project_name
      case 'status':
        return <TestStatus status={x.status} />
      case 'languages':
        return [x.lang_ru && t('test.langRu'), x.lang_kk && t('test.langKk')].filter(Boolean).join(', ')
      case 'questions':
        return x.question_count
      default:
        return formatDateTime(x.updated_at)
    }
  }

  return (
    <div className="ui-table-wrap">
      <Table aria-label={t('tests.title')} className="ui-table" data-busy={busy || undefined}>
        <TableHeader columns={columns}>
          {(c) => (
            <Column id={c.id} isRowHeader={c.id === 'name'}>
              {c.label}
            </Column>
          )}
        </TableHeader>
        <TableBody
          items={items}
          renderEmptyState={() => <div className="ui-table__empty">{loading ? t('common.loading') : t('tests.empty')}</div>}
        >
          {(x) => (
            <Row id={x.id} href={`/tests/${x.id}`} columns={columns}>
              {(c) => <Cell>{cell(x, c.id)}</Cell>}
            </Row>
          )}
        </TableBody>
      </Table>
    </div>
  )
}
