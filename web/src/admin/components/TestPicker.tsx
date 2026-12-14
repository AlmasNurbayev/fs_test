import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, ComboBox, Input, Label, ListBox, ListBoxItem, Popover, type Key } from 'react-aria-components'

import { api, unwrap } from '@shared/api'

import { useI18n } from '../i18n'

type Item = { id: number | 'all'; name: string; detail?: string }

/**
 * Выбор тестирования с поиском на сервере по названию на обоих языках: тестирований много,
 * поэтому в списке — первые 20 совпадений. Первый вариант — «Все тестирования» (undefined).
 * clientId сужает список до тестирований проектов клиента.
 */
export function TestPicker({ value, onChange, clientId }: {
  value: number | undefined
  onChange: (v: number | undefined) => void
  clientId?: number
}) {
  const { t } = useI18n()
  // null — пользователь ничего не вводил: в поле название выбранного тестирования.
  const [typed, setTyped] = useState<string | null>(null)
  const selected = useQuery({
    queryKey: ['tests', value],
    queryFn: () => unwrap(api.GET('/tests/{testId}', { params: { path: { testId: value ?? 0 } } })),
    enabled: value !== undefined,
  })
  const allName = t('testPicker.all')
  const selectedName = value === undefined ? allName : (selected.data?.name ?? selected.data?.name_kk ?? undefined)
  const text = typed ?? selectedName ?? ''
  const search = typed === null || typed === selectedName ? '' : typed.trim()
  const list = useQuery({
    queryKey: ['tests', 'picker', search, clientId],
    queryFn: () => unwrap(api.GET('/tests', { params: { query: { q: search || undefined, client_id: clientId, sort: '-created_at', limit: 20 } } })),
    placeholderData: keepPreviousData,
  })
  const items: Item[] = [
    ...(search === '' ? [{ id: 'all' as const, name: allName }] : []),
    ...(list.data?.items ?? []).map((x) => ({
      id: x.id,
      name: x.name ?? x.name_kk ?? '',
      detail: [x.client_name, x.project_name, x.status === 'published' ? '' : t(`test.status.${x.status}`)].filter(Boolean).join(' · '),
    })),
  ]

  return (
    <ComboBox<Item>
      className="ui-combobox"
      items={items}
      selectedKey={value ?? 'all'}
      onSelectionChange={(k: Key | null) => {
        if (k === null) return
        setTyped(null)
        onChange(k === 'all' ? undefined : Number(k))
      }}
      inputValue={text}
      onInputChange={setTyped}
      menuTrigger="focus"
      allowsEmptyCollection
    >
      <Label className="ui-field__label">{t('testPicker.label')}</Label>
      <div className="ui-combobox__group">
        <Input className="ui-input" placeholder={t('testPicker.placeholder')} />
        <Button className="ui-combobox__button" aria-label={t('testPicker.open')}>
          <span className="ui-select__chevron" aria-hidden="true" />
        </Button>
      </div>
      <Popover className="ui-popover">
        <ListBox<Item> className="ui-listbox" renderEmptyState={() => <div className="ui-listbox__empty">{t('testPicker.empty')}</div>}>
          {(x) => (
            <ListBoxItem id={x.id} textValue={x.name} className="ui-listbox__item">
              {x.name}
              {x.detail && <span className="ui-muted"> · {x.detail}</span>}
            </ListBoxItem>
          )}
        </ListBox>
      </Popover>
    </ComboBox>
  )
}
