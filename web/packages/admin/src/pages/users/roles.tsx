import { Tag } from 'antd'

import type { Role } from '@fs/shared/api'

import { useI18n } from '../../i18n'

export function RoleTags({ roles }: { roles: Role[] }) {
  const { tryT } = useI18n()
  return (
    <>
      {roles.map((r) => (
        <Tag key={r} color={r === 'admin' ? 'gold' : undefined}>
          {tryT(`role.${r}`) ?? r}
        </Tag>
      ))}
    </>
  )
}
