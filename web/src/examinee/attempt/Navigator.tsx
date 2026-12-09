import type { Attempt } from '@shared/api'

import { useI18n } from '../i18n'

export interface Mark {
  position: number
  status: Attempt['questions'][number]['status']
  flagged: boolean
}

/** Панель номеров: отвечен / не отвечен / отмечен «вернуться позже» (FR-AT-3). */
export function Navigator({ marks, current, onGo }: { marks: Mark[]; current: number; onGo: (position: number) => void }) {
  const { t } = useI18n()
  return (
    <nav aria-label={t('attempt.nav')}>
      <ol className="ui-nav">
        {marks.map((m) => {
          const answered = m.status === 'answered'
          const label = `${t('attempt.navItem', { n: m.position })}: ${t(answered ? 'attempt.status.answered' : 'attempt.status.unanswered')}${
            m.flagged ? `, ${t('attempt.status.flagged')}` : ''
          }`
          const cls = ['ui-nav__item', answered && 'ui-nav__item--answered', m.flagged && 'ui-nav__item--flagged', m.position === current && 'ui-nav__item--current']
          return (
            <li key={m.position}>
              <button
                type="button"
                className={cls.filter(Boolean).join(' ')}
                aria-label={label}
                aria-current={m.position === current ? 'step' : undefined}
                onClick={() => onGo(m.position)}
              >
                {m.position}
              </button>
            </li>
          )
        })}
      </ol>
    </nav>
  )
}
