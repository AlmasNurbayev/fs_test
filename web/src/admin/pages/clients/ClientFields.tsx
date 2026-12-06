import type { Control } from 'react-hook-form'

import type { ClientForm } from '@shared/schemas'

import { TextField } from '../../form/fields'
import { useI18n } from '../../i18n'

/** Поля клиента (FR-CL-1). */
export function ClientFields({ control }: { control: Control<ClientForm> }) {
  const { t } = useI18n()
  return (
    <>
      <TextField control={control} name="name" label={t('client.name')} autoComplete="off" required />
      <TextField control={control} name="code" label={t('client.code')} hint={t('client.codeHint')} autoComplete="off" required />
      <TextField control={control} name="inn" label={t('client.inn')} autoComplete="off" />
      <TextField control={control} name="contact_name" label={t('client.contactName')} autoComplete="off" />
      <TextField control={control} name="email" type="email" label={t('client.email')} autoComplete="off" />
      <TextField control={control} name="phone" label={t('client.phone')} autoComplete="off" />
      <TextField control={control} name="note" label={t('client.note')} autoComplete="off" />
    </>
  )
}
