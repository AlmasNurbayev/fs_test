import type { Role } from '@shared/api'

import { useI18n } from '../../i18n'
import { Tag } from '../../ui/Card'

export function RoleTags({ roles }: { roles: Role[] }) {
  const { tryT } = useI18n()
  return (
    <>
      {roles.map((r) => (
        <Tag key={r} tone={r === 'admin' ? 'warning' : undefined}>
          {tryT(`role.${r}`) ?? r}
        </Tag>
      ))}
    </>
  )
}
