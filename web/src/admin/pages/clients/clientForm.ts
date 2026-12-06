// Преобразования формы клиента и тела запроса (FR-CL-1).
import type { Client } from '@shared/api'
import { emailOrNull, textOrNull, type ClientForm } from '@shared/schemas'

export const CLIENT_FIELDS = ['code', 'name', 'inn', 'contact_name', 'email', 'phone', 'note'] as const

export const emptyClient: ClientForm = { code: '', name: '', inn: '', contact_name: '', email: '', phone: '', note: '', is_active: true }

export function clientToForm(c: Client): ClientForm {
  return {
    code: c.code,
    name: c.name,
    inn: c.inn ?? '',
    contact_name: c.contact_name ?? '',
    email: c.email ?? '',
    phone: c.phone ?? '',
    note: c.note ?? '',
    is_active: c.is_active,
  }
}

/** Тело запроса создания: пустые необязательные поля — null. Статус задаётся при изменении. */
export function clientBody(v: ClientForm) {
  return {
    code: v.code,
    name: v.name,
    inn: textOrNull(v.inn),
    contact_name: textOrNull(v.contact_name),
    email: emailOrNull(v.email),
    phone: textOrNull(v.phone),
    note: textOrNull(v.note),
  }
}
