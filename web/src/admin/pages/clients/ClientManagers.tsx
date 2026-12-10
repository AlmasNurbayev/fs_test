import { useQuery } from '@tanstack/react-query'
import { Link } from 'wouter'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../i18n'
import { Loading } from '../../ui/Button'
import { Alert, Tag } from '../../ui/Card'

/**
 * Менеджеры, которые видят клиента (FR-ROLE-2, решение 114): привязанные к нему и не
 * ограниченные списком клиентов. Только администратору: привязки он меняет в карточке
 * пользователя, сюда ведут ссылки.
 */
export function ClientManagers({ clientId }: { clientId: number }) {
  const { t, tryT } = useI18n()
  const managers = useQuery({
    queryKey: ['clients', clientId, 'managers'],
    queryFn: () => unwrap(api.GET('/clients/{clientId}/managers', { params: { path: { clientId } } })),
  })
  const items = managers.data?.items ?? []
  const bound = items.filter((m) => !m.all_clients)
  const free = items.filter((m) => m.all_clients)

  return (
    <div className="fs-section">
      <h3>{t('client.managers')}</h3>
      <p className="ui-muted">{t('client.managersHint')}</p>
      {managers.isLoading && <Loading label={t('common.loading')} />}
      {managers.isError && <Alert tone="error" title={errorText(managers.error, tryT)} />}
      {managers.data && (
        <>
          {bound.length === 0 ? <p>{t('client.managersNone')}</p> : <ManagerList items={bound} />}
          {free.length > 0 && (
            <>
              <p className="ui-muted">{t('client.managersAll')}</p>
              <ManagerList items={free} />
            </>
          )}
        </>
      )}
    </div>
  )
}

type Manager = { id: number; login: string; full_name: string; is_active: boolean }

function ManagerList({ items }: { items: Manager[] }) {
  const { t } = useI18n()
  return (
    <ul className="fs-plain-list">
      {items.map((m) => (
        <li key={m.id}>
          <Link href={`/users/${m.id}`} className="ui-link">
            {m.full_name}
          </Link>{' '}
          <span className="ui-muted">{m.login}</span>
          {!m.is_active && (
            <>
              {' '}
              <Tag>{t('users.blocked')}</Tag>
            </>
          )}
        </li>
      ))}
    </ul>
  )
}
