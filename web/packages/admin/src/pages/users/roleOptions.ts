import { STAFF_ROLES, type Role } from '@fs/shared/api'

type TryT = (key: string) => string | undefined

const ALL_ROLES: readonly Role[] = ['admin', 'author', 'manager', 'client_rep', 'examinee']

/** Варианты ролей для списков: по умолчанию — роли сотрудников организатора. */
export function roleOptions(tryT: TryT, all = false) {
  return (all ? ALL_ROLES : STAFF_ROLES).map((r) => ({ value: r, label: tryT(`role.${r}`) ?? r }))
}
