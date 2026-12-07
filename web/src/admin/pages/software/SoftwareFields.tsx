// Поля ПО из справочника (FR-PT-7).
import type { Control } from 'react-hook-form'

import type { SoftwareForm } from '@shared/schemas'

import { TextField } from '../../form/fields'
import { useI18n } from '../../i18n'

export function SoftwareFields({ control }: { control: Control<SoftwareForm> }) {
  const { t } = useI18n()
  return (
    <>
      <TextField control={control} name="name" label={t('software.name')} hint={t('software.nameHint')} autoComplete="off" required />
      <TextField control={control} name="short_name" label={t('software.shortName')} hint={t('software.shortNameHint')} autoComplete="off" required />
    </>
  )
}
