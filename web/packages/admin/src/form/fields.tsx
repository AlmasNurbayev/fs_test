// Тонкие обёртки полей Ant Design для React Hook Form (решение 49): состояние и проверки —
// в RHF и Zod, Ant Design только рисует. Form из Ant Design не используется.
import { Checkbox, Input, Switch } from 'antd'
import type { ReactNode } from 'react'
import { useController, type Control, type FieldPath, type FieldValues } from 'react-hook-form'

import { fieldText } from '@fs/shared/errors'

import { useI18n } from '../i18n'

interface FieldProps<T extends FieldValues> {
  control: Control<T>
  name: FieldPath<T>
  label: string
  hint?: ReactNode
  required?: boolean
}

function Shell({ id, label, hint, error, required, group, children }: {
  id: string
  label: string
  hint?: ReactNode
  error?: string
  required?: boolean
  /** Группа флажков: fieldset с legend вместо label. */
  group?: boolean
  children: ReactNode
}) {
  const caption = (
    <>
      {label}
      {required && <span className="fs-field__required" aria-hidden="true"> *</span>}
    </>
  )
  const note = error ? (
    <div className="fs-field__error" id={`${id}-error`} role="alert">
      {error}
    </div>
  ) : (
    hint && <div className="fs-field__hint" id={`${id}-hint`}>{hint}</div>
  )
  if (group) {
    return (
      <fieldset className="fs-field fs-field--group" id={id}>
        <legend className="fs-field__label">{caption}</legend>
        {children}
        {note}
      </fieldset>
    )
  }
  return (
    <div className="fs-field">
      <label className="fs-field__label" htmlFor={id}>
        {caption}
      </label>
      {children}
      {note}
    </div>
  )
}

function useField<T extends FieldValues>(control: Control<T>, name: FieldPath<T>) {
  const { tryT } = useI18n()
  const { field, fieldState } = useController({ control, name })
  const id = `f-${name}`
  const error = fieldState.error?.message ? fieldText(fieldState.error.message, tryT) : undefined
  const aria = {
    id,
    'aria-invalid': error ? true : undefined,
    'aria-describedby': error ? `${id}-error` : undefined,
  }
  return { field, error, id, aria, status: error ? ('error' as const) : undefined }
}

export function TextField<T extends FieldValues>({ control, name, label, hint, required, autoComplete }: FieldProps<T> & {
  autoComplete?: string
}) {
  const { field, error, id, aria, status } = useField(control, name)
  return (
    <Shell id={id} label={label} hint={hint} error={error} required={required}>
      <Input
        {...aria}
        ref={field.ref}
        name={field.name}
        value={(field.value as string | undefined) ?? ''}
        onChange={(e) => field.onChange(e.target.value)}
        onBlur={field.onBlur}
        status={status}
        autoComplete={autoComplete}
      />
    </Shell>
  )
}

export function PasswordField<T extends FieldValues>({ control, name, label, hint, required, autoComplete }: FieldProps<T> & {
  autoComplete: 'current-password' | 'new-password' | 'off'
}) {
  const { field, error, id, aria, status } = useField(control, name)
  return (
    <Shell id={id} label={label} hint={hint} error={error} required={required}>
      <Input.Password
        {...aria}
        ref={field.ref}
        name={field.name}
        value={(field.value as string | undefined) ?? ''}
        onChange={(e) => field.onChange(e.target.value)}
        onBlur={field.onBlur}
        status={status}
        autoComplete={autoComplete}
      />
    </Shell>
  )
}

export function CheckboxGroupField<T extends FieldValues>({ control, name, label, hint, required, options }: FieldProps<T> & {
  options: { value: string; label: string; disabled?: boolean }[]
}) {
  const { field, error, id, status } = useField(control, name)
  return (
    <Shell id={id} label={label} hint={hint} error={error} required={required} group>
      <Checkbox.Group
        className={status ? 'fs-field__group fs-field__group--error' : 'fs-field__group'}
        value={(field.value as string[] | undefined) ?? []}
        onChange={(v) => field.onChange(v)}
        options={options}
      />
    </Shell>
  )
}

export function SwitchField<T extends FieldValues>({ control, name, label, hint, disabled }: FieldProps<T> & { disabled?: boolean }) {
  const { field, error, id } = useField(control, name)
  return (
    <Shell id={id} label={label} hint={hint} error={error}>
      <div>
        <Switch id={id} ref={field.ref} checked={!!field.value} onChange={(v) => field.onChange(v)} disabled={disabled} />
      </div>
    </Shell>
  )
}
