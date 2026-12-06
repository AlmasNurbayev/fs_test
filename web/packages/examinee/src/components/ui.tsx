// Лёгкие компоненты интерфейса тестируемого (решение 46): без UI-кита, стили — из токенов.
import { useId, useState, type ButtonHTMLAttributes, type InputHTMLAttributes, type ReactNode, type Ref } from 'react'

import { useI18n, type Lang } from '../i18n'

export function Button({ variant = 'primary', loading, children, disabled, ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: 'primary' | 'secondary' | 'link'
  loading?: boolean
}) {
  return (
    <button {...rest} className={`ui-button ui-button--${variant}`} disabled={disabled || loading} aria-busy={loading || undefined}>
      {loading && <span className="ui-spinner" aria-hidden="true" />}
      {children}
    </button>
  )
}

export function Card({ children, narrow }: { children: ReactNode; narrow?: boolean }) {
  return <section className={narrow ? 'ui-card ui-card--narrow' : 'ui-card'}>{children}</section>
}

export function ErrorBox({ children }: { children: ReactNode }) {
  return (
    <div className="ui-error" role="alert">
      {children}
    </div>
  )
}

type InputProps = InputHTMLAttributes<HTMLInputElement> & {
  label: string
  error?: string
  password?: boolean
  ref?: Ref<HTMLInputElement>
}

/** Поле с подписью и ошибкой; работает с register() из React Hook Form. */
export function Field({ label, error, password, ref, ...input }: InputProps) {
  const { t } = useI18n()
  const id = useId()
  const [shown, setShown] = useState(false)
  return (
    <div className="ui-field">
      <label className="ui-field__label" htmlFor={id}>
        {label}
      </label>
      <div className="ui-field__control">
        <input
          {...input}
          ref={ref}
          id={id}
          type={password && !shown ? 'password' : 'text'}
          className={error ? 'ui-input ui-input--error' : 'ui-input'}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
        />
        {password && (
          <button
            type="button"
            className="ui-field__toggle"
            onClick={() => setShown((v) => !v)}
            aria-label={shown ? t('common.hidePassword') : t('common.showPassword')}
            aria-pressed={shown}
          >
            {shown ? '🙈' : '👁'}
          </button>
        )}
      </div>
      {error && (
        <div className="ui-field__error" id={`${id}-error`}>
          {error}
        </div>
      )}
    </div>
  )
}

/** Переключатель языка интерфейса «РУС / ҚАЗ» (FR-LANG-8). */
export function LangSwitch({ onChange }: { onChange?: (lang: Lang) => void }) {
  const { t, lang, setLang } = useI18n()
  const langs: Lang[] = ['ru', 'kk']
  return (
    <fieldset className="ui-lang">
      <legend className="ui-visually-hidden">{t('lang.label')}</legend>
      {langs.map((l) => (
        <button
          key={l}
          type="button"
          lang={l}
          aria-pressed={lang === l}
          className={lang === l ? 'ui-lang__item ui-lang__item--active' : 'ui-lang__item'}
          onClick={() => {
            setLang(l)
            onChange?.(l)
          }}
        >
          {t(l === 'ru' ? 'lang.ru' : 'lang.kk')}
        </button>
      ))}
    </fieldset>
  )
}
