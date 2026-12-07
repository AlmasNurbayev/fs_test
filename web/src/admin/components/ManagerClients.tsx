import { useQueries } from '@tanstack/react-query'

import { api, unwrap } from '@shared/api'

import { useI18n } from '../i18n'
import { Button } from '../ui/Button'
import { Tag } from '../ui/Card'
import { ClientPicker } from './ClientPicker'

/**
 * Клиенты, которыми ограничен менеджер (FR-ROLE-2): без привязок менеджер видит всех
 * клиентов, с привязками — только их. Названия грузятся по ID: привязок у менеджера немного.
 */
export function ManagerClients({ value, onChange, disabled }: {
  value: number[]
  onChange: (ids: number[]) => void
  disabled?: boolean
}) {
  const { t } = useI18n()
  const clients = useQueries({
    queries: value.map((id) => ({
      queryKey: ['clients', id],
      queryFn: () => unwrap(api.GET('/clients/{clientId}', { params: { path: { clientId: id } } })),
    })),
  })

  return (
    <div className="ui-field">
      <div className="ui-field__label">{t('user.clients')}</div>
      {value.length === 0 ? (
        <p className="ui-muted">{t('user.clientsAll')}</p>
      ) : (
        <ul className="fs-bound-clients">
          {value.map((id, i) => {
            const c = clients[i]?.data
            return (
              <li key={id}>
                {c ? c.name : `#${id}`}
                {c && !c.is_active && <Tag>{t('clients.archived')}</Tag>}
                <Button size="sm" variant="quiet" isDisabled={disabled} onPress={() => onChange(value.filter((x) => x !== id))}>
                  {t('user.clientRemove')}
                </Button>
              </li>
            )
          })}
        </ul>
      )}
      {!disabled && (
        <ClientPicker
          label={t('user.clientAdd')}
          value={undefined}
          onChange={(c) => {
            if (typeof c === 'number' && !value.includes(c)) onChange([...value, c])
          }}
        />
      )}
      <div className="ui-field__hint">{t('user.clientsHint')}</div>
    </div>
  )
}
