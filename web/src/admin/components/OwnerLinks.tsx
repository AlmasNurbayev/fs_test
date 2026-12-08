import { Link } from 'wouter'

import { canReadClients } from '@shared/api'
import { useMe } from '@shared/session'

import { useI18n } from '../i18n'

/** «Клиент: <название>» — ссылкой на карточку клиента, если пользователю она доступна. */
export function ClientRef({ id, name }: { id: number; name: string }) {
  const { t } = useI18n()
  const me = useMe().data
  return (
    <>
      {t('project.clientLabel')}{' '}
      {canReadClients(me) ? (
        <Link href={`/clients/${id}`} className="ui-link">
          {name}
        </Link>
      ) : (
        name
      )}
    </>
  )
}

/** «проект: <название>» — ссылкой на карточку проекта. */
export function ProjectRef({ id, name }: { id: number; name: string }) {
  const { t } = useI18n()
  return (
    <>
      {t('test.projectLabel')}{' '}
      <Link href={`/projects/${id}`} className="ui-link">
        {name}
      </Link>
    </>
  )
}
