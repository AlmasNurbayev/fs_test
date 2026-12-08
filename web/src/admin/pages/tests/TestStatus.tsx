import type { Test } from '@shared/api'

import { useI18n } from '../../i18n'
import { Tag } from '../../ui/Card'
import { Select } from '../../ui/inputs'

export type TestStatusFilter = Test['status'] | 'current'

/** Статус тестирования (FR-T-12). */
export function TestStatus({ status }: { status: Test['status'] }) {
  const { t } = useI18n()
  return <Tag tone={status === 'published' ? 'success' : undefined}>{t(`test.status.${status}`)}</Tag>
}

/** Фильтр списка: сначала без архива; «Все» — вместе с ним. */
export function StatusFilter({ value, onChange }: {
  value: TestStatusFilter | undefined
  onChange: (v: TestStatusFilter | undefined) => void
}) {
  const { t } = useI18n()
  return (
    <Select<TestStatusFilter>
      label={t('tests.col.status')}
      allLabel={t('common.all')}
      value={value}
      onChange={onChange}
      options={(['current', 'draft', 'published', 'archived'] as const).map((v) => ({ value: v, label: t(`tests.filter.${v}`) }))}
    />
  )
}
