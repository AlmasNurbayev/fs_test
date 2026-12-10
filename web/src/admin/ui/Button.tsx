// Кнопки и индикатор загрузки админки на React Aria (решение 63): поведение и доступность —
// из библиотеки, внешний вид — классы ui-* из ui.css на токенах --fs-*.
import type { ReactNode } from 'react'
import { Button as AriaButton, type ButtonProps as AriaButtonProps } from 'react-aria-components'

import { useReadOnly } from './readOnly'

export type ButtonVariant = 'primary' | 'secondary' | 'danger' | 'quiet'

export interface ButtonProps extends Omit<AriaButtonProps, 'className' | 'children' | 'isPending'> {
  variant?: ButtonVariant
  size?: 'md' | 'sm'
  /** Идёт запрос: кнопка показывает индикатор и не нажимается, фокус остаётся на ней. */
  loading?: boolean
  children: ReactNode
}

export function Button({ variant = 'secondary', size = 'md', loading, children, ...rest }: ButtonProps) {
  // Внутри «только просмотра» кнопки действий недоступны (ReadOnly).
  const readOnly = useReadOnly()
  return (
    <AriaButton {...rest} isDisabled={readOnly || rest.isDisabled} isPending={loading} className={`ui-button ui-button--${variant} ui-button--${size}`}>
      {loading && <Spinner />}
      {children}
    </AriaButton>
  )
}

export function Spinner() {
  return <span className="ui-spinner" aria-hidden="true" />
}

/** Загрузка страницы или раздела. */
export function Loading({ label }: { label: string }) {
  return (
    <output className="ui-loading" aria-label={label}>
      <Spinner />
    </output>
  )
}
