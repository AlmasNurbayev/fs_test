import { STAFF_ROLES } from '@shared/api'

type TryT = (key: string) => string | undefined

/** Роли сотрудников организатора: тестируемые ведутся на странице сотрудников клиентов. */
export function roleOptions(tryT: TryT) {
  return STAFF_ROLES.map((r) => ({ value: r, label: tryT(`role.${r}`) ?? r }))
}
