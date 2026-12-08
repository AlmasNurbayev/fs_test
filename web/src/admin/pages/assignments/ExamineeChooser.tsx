import { useState } from 'react'
import { Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'

import type { Candidate } from '@shared/api'

import { useI18n } from '../../i18n'
import { Button } from '../../ui/Button'
import { Tag } from '../../ui/Card'
import { CheckboxInput, SearchInput, Select } from '../../ui/inputs'
import { Pagination } from '../../ui/Pagination'
import { matchCandidate } from './assignmentUtils'

const PAGE_SIZE = 10
const MAX = 500

/**
 * Подбор сотрудников клиента (FR-AS-1): поиск, подразделение и «отметить всех найденных» —
 * только помощь при выборе, назначение получают отмеченные. Уже назначенные не отмечаются.
 */
export function ExamineeChooser({ examinees, selected, onChange }: {
  examinees: Candidate[]
  selected: number[]
  onChange: (ids: number[]) => void
}) {
  const { t } = useI18n()
  const [q, setQ] = useState('')
  const [department, setDepartment] = useState<string | undefined>(undefined)
  const [page, setPage] = useState(1)
  const found = examinees.filter((c) => matchCandidate(c, q, department))
  const free = found.filter((c) => !c.assigned).map((c) => c.id)
  const departments = [...new Set(examinees.flatMap((c) => (c.department ? [c.department] : [])))].sort((a, b) =>
    a.localeCompare(b, 'ru'),
  )
  const shown = found.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE)
  const toggle = (id: number, on: boolean) => onChange(on ? [...selected, id] : selected.filter((x) => x !== id))

  return (
    <>
      <div className="fs-filters">
        <SearchInput
          label={t('common.search')}
          placeholder={t('assign.search')}
          defaultValue={q}
          onSubmit={(v) => {
            setQ(v)
            setPage(1)
          }}
        />
        {departments.length > 0 && (
          <Select
            label={t('assign.department')}
            allLabel={t('common.all')}
            value={department}
            onChange={(v) => {
              setDepartment(v)
              setPage(1)
            }}
            options={departments.map((d) => ({ value: d, label: d }))}
          />
        )}
        <Button isDisabled={free.length === 0} onPress={() => onChange([...new Set([...selected, ...free])])}>
          {t('assign.markAll', { n: free.length })}
        </Button>
        <Button variant="quiet" isDisabled={selected.length === 0} onPress={() => onChange([])}>
          {t('question.unselect')}
        </Button>
      </div>
      <p>
        <strong>{t('assign.selected', { n: selected.length })}</strong>
        {selected.length > MAX && <span className="ui-field__error"> {t('assign.tooMany', { n: MAX })}</span>}
      </p>
      <div className="ui-table-wrap">
        <Table aria-label={t('assign.people')} className="ui-table">
          <TableHeader>
            <Column id="mark">{t('picker.mark')}</Column>
            <Column id="name" isRowHeader>
              {t('assignments.col.person')}
            </Column>
            <Column id="job">{t('assign.job')}</Column>
            <Column id="state">{t('assignments.col.status')}</Column>
          </TableHeader>
          <TableBody
            items={shown}
            // Строка зависит не только от своего элемента, но и от отметок.
            dependencies={[selected]}
            renderEmptyState={() => <div className="ui-table__empty">{t('assign.nobody')}</div>}
          >
            {(c) => (
              <Row id={c.id}>
                <Cell>
                  <CheckboxInput
                    label={c.login}
                    value={selected.includes(c.id)}
                    disabled={c.assigned}
                    onChange={(on) => toggle(c.id, on)}
                  />
                </Cell>
                <Cell>
                  {c.full_name}
                  {c.personnel_no && <div className="ui-muted">{c.personnel_no}</div>}
                </Cell>
                <Cell>
                  {c.position}
                  <div className="ui-muted">{c.department}</div>
                </Cell>
                <Cell>{c.assigned && <Tag tone="accent">{t('assign.already')}</Tag>}</Cell>
              </Row>
            )}
          </TableBody>
        </Table>
      </div>
      <Pagination page={page} pageSize={PAGE_SIZE} total={found.length} onChange={setPage} />
    </>
  )
}
