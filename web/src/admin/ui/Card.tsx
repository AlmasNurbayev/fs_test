// Простые блоки разметки: карточка, сообщение, метка, страница-результат.
import type { ReactNode } from 'react'

export function Card({ title, extra, narrow, children }: {
  title?: ReactNode
  extra?: ReactNode
  narrow?: boolean
  children: ReactNode
}) {
  return (
    <section className={narrow ? 'ui-card ui-card--narrow' : 'ui-card'}>
      {(title || extra) && (
        <header className="ui-card__header">
          {title && <h2 className="ui-card__title">{title}</h2>}
          {extra && <div className="ui-card__extra">{extra}</div>}
        </header>
      )}
      <div className="ui-card__body">{children}</div>
    </section>
  )
}

export type Tone = 'error' | 'warning' | 'info' | 'success'

/** Сообщение в потоке страницы. Ошибка объявляется экранным дикторам сразу (role="alert"). */
export function Alert({ tone, title, children }: { tone: Tone; title: ReactNode; children?: ReactNode }) {
  return (
    <div className={`ui-alert ui-alert--${tone}`} role={tone === 'error' ? 'alert' : 'status'}>
      <div className="ui-alert__title">{title}</div>
      {children && <div className="ui-alert__body">{children}</div>}
    </div>
  )
}

export function Tag({ tone, children }: { tone?: Tone | 'accent'; children: ReactNode }) {
  return <span className={tone ? `ui-tag ui-tag--${tone}` : 'ui-tag'}>{children}</span>
}

/** Целая страница-итог: нет доступа, не найдено, ошибка загрузки. */
export function Result({ title, text, actions }: { title: ReactNode; text?: ReactNode; actions?: ReactNode }) {
  return (
    <section className="ui-result">
      <h1 className="ui-result__title">{title}</h1>
      {text && <p className="ui-result__text">{text}</p>}
      {actions && <div className="ui-result__actions">{actions}</div>}
    </section>
  )
}
