import type { Control } from 'react-hook-form'

import type { ProjectForm } from '@shared/schemas'

import { TextAreaField, TextField } from '../../form/fields'
import { useI18n } from '../../i18n'

/** Поля проекта клиента (FR-PT-1). */
export function ProjectFields({ control }: { control: Control<ProjectForm> }) {
  const { t } = useI18n()
  return (
    <>
      <TextField control={control} name="name" label={t('project.name')} hint={t('project.nameHint')} autoComplete="off" required />
      <TextField control={control} name="code" label={t('project.code')} hint={t('project.codeHint')} autoComplete="off" required />
      <TextAreaField control={control} name="description" label={t('project.description')} rows={4} />
    </>
  )
}
