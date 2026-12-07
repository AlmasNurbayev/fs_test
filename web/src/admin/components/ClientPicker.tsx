import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, ComboBox, Input, Label, ListBox, ListBoxItem, Popover, type Key } from 'react-aria-components'

import { api, unwrap } from '@shared/api'

import { useI18n } from '../i18n'

/** Выбранный клиент или «все клиенты». */
export type ClientChoice = number | 'all'

type Item = { id: number | 'all' | 'org'; name: string; code?: string; archived?: boolean }

/**
 * Выбор клиента с поиском на сервере по названию и коду (FR-CL-2): клиентов может быть
 * много, поэтому в списке — первые 20 совпадений. С allowAll первый вариант — «Все клиенты».
 */
export function ClientPicker({ value, onChange, allowAll, allLabel, label, library }: {
  value: ClientChoice | 'org' | undefined
  onChange: (v: ClientChoice) => void
  /** Ещё один вариант не из клиентов — библиотека организатора, когда она не то же, что «все». */
  library?: { label: string; onSelect: () => void }
  allowAll?: boolean
  /** Подпись варианта 'all'; по умолчанию — «Все клиенты». */
  allLabel?: string
  /** Подпись поля; по умолчанию — «Клиент». */
  label?: string
}) {
  const { t } = useI18n()
  // null — пользователь ничего не вводил: в поле название выбранного клиента.
  const [typed, setTyped] = useState<string | null>(null)
  const clientId = typeof value === 'number' ? value : undefined
  const selected = useQuery({
    queryKey: ['clients', clientId],
    queryFn: () => unwrap(api.GET('/clients/{clientId}', { params: { path: { clientId: clientId ?? 0 } } })),
    enabled: clientId !== undefined,
  })
  const allName = allLabel ?? t('clientPicker.all')
  const selectedName = value === 'all' ? allName : value === 'org' ? library?.label : selected.data?.name
  const text = typed ?? selectedName ?? ''
  const search = typed === null || typed === selectedName ? '' : typed.trim()
  const list = useQuery({
    queryKey: ['clients', 'picker', search],
    queryFn: () => unwrap(api.GET('/clients', { params: { query: { q: search || undefined, limit: 20 } } })),
    placeholderData: keepPreviousData,
  })
  const items: Item[] = [
    ...(allowAll && search === '' ? [{ id: 'all' as const, name: allName }] : []),
    ...(library && search === '' ? [{ id: 'org' as const, name: library.label }] : []),
    ...(list.data?.items ?? []).map((c) => ({ id: c.id, name: c.name, code: c.code, archived: !c.is_active })),
  ]

  return (
    <ComboBox<Item>
      className="ui-combobox"
      items={items}
      selectedKey={value ?? null}
      onSelectionChange={(k: Key | null) => {
        if (k === null) return
        setTyped(null)
        if (k === 'org') library?.onSelect()
        else onChange(k === 'all' ? 'all' : Number(k))
      }}
      inputValue={text}
      onInputChange={setTyped}
      menuTrigger="focus"
      allowsEmptyCollection
    >
      <Label className="ui-field__label">{label ?? t('clientPicker.label')}</Label>
      <div className="ui-combobox__group">
        <Input className="ui-input" placeholder={t('clientPicker.placeholder')} />
        <Button className="ui-combobox__button" aria-label={t('clientPicker.open')}>
          <span className="ui-select__chevron" aria-hidden="true" />
        </Button>
      </div>
      <Popover className="ui-popover">
        <ListBox<Item> className="ui-listbox" renderEmptyState={() => <div className="ui-listbox__empty">{t('clientPicker.empty')}</div>}>
          {(c) => (
            <ListBoxItem id={c.id} textValue={c.name} className="ui-listbox__item">
              {c.name}
              {c.code && (
                <span className="ui-muted">
                  {' '}
                  · {c.code}
                  {c.archived ? ` · ${t('clients.archived')}` : ''}
                </span>
              )}
            </ListBoxItem>
          )}
        </ListBox>
      </Popover>
    </ComboBox>
  )
}
