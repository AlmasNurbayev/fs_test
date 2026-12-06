// Поля форм: React Hook Form + Zod (решение 49) поверх полей ui/inputs на React Aria.
// Состояние и правила — в RHF и Zod, компоненты только рисуют.
import type { ReactNode } from 'react'
import { useController, type Control, type FieldPath, type FieldValues } from 'react-hook-form'

import { fieldText } from '@shared/i18n/errors'

import { useI18n } from '../i18n'
import { CheckboxGroupInput, PasswordInput, SwitchInput, TextAreaInput, TextInput } from '../ui/inputs'

interface FieldProps<T extends FieldValues> {
  control: Control<T>
  name: FieldPath<T>
  label: string
  hint?: ReactNode
  required?: boolean
}

function useField<T extends FieldValues>(control: Control<T>, name: FieldPath<T>) {
  const { tryT } = useI18n()
  const { field, fieldState } = useController({ control, name })
  const error = fieldState.error?.message ? fieldText(fieldState.error.message, tryT) : undefined
  return { field, error }
}

export function TextField<T extends FieldValues>({ control, name, label, hint, required, autoComplete, type }: FieldProps<T> & {
  autoComplete?: string
  type?: 'text' | 'email' | 'date'
}) {
  const { field, error } = useField(control, name)
  return (
    <TextInput
      label={label}
      hint={hint}
      error={error}
      required={required}
      name={field.name}
      value={(field.value as string | undefined) ?? ''}
      onChange={field.onChange}
      onBlur={field.onBlur}
      inputRef={field.ref}
      autoComplete={autoComplete}
      type={type}
    />
  )
}

export function PasswordField<T extends FieldValues>({ control, name, label, hint, required, autoComplete }: FieldProps<T> & {
  autoComplete: 'current-password' | 'new-password' | 'off'
}) {
  const { field, error } = useField(control, name)
  return (
    <PasswordInput
      label={label}
      hint={hint}
      error={error}
      required={required}
      name={field.name}
      value={(field.value as string | undefined) ?? ''}
      onChange={field.onChange}
      onBlur={field.onBlur}
      inputRef={field.ref}
      autoComplete={autoComplete}
    />
  )
}

export function CheckboxGroupField<T extends FieldValues>({ control, name, label, hint, required, options }: FieldProps<T> & {
  options: { value: string; label: string; disabled?: boolean }[]
}) {
  const { field, error } = useField(control, name)
  return (
    <CheckboxGroupInput
      label={label}
      hint={hint}
      error={error}
      required={required}
      value={(field.value as string[] | undefined) ?? []}
      onChange={field.onChange}
      options={options}
    />
  )
}

export function SwitchField<T extends FieldValues>({ control, name, label, hint, disabled }: FieldProps<T> & { disabled?: boolean }) {
  const { field } = useField(control, name)
  return <SwitchInput label={label} hint={hint} value={!!field.value} onChange={field.onChange} disabled={disabled} />
}

export function TextAreaField<T extends FieldValues>({ control, name, label, hint, required, rows }: FieldProps<T> & { rows?: number }) {
  const { field, error } = useField(control, name)
  return (
    <TextAreaInput
      label={label}
      hint={hint}
      error={error}
      required={required}
      name={field.name}
      value={(field.value as string | undefined) ?? ''}
      onChange={field.onChange}
      onBlur={field.onBlur}
      rows={rows}
    />
  )
}
