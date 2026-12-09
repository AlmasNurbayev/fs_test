import { useEffect } from 'react'

import { useI18n } from '../i18n'
import { formatRemaining, useRemaining, type Clock } from './clock'

/** Таймер: время считает сервер, здесь оно только показывается (FR-AT-3, FR-AT-6). */
export function Timer({ clock, onExpired }: { clock: Clock; onExpired: () => void }) {
  const { t } = useI18n()
  const ms = useRemaining(clock)
  const expired = ms <= 0
  useEffect(() => {
    if (expired) onExpired()
  }, [expired, onExpired])
  const { days, clock: text } = formatRemaining(ms)
  const warn = ms <= 5 * 60_000
  return (
    <div className={warn ? 'ui-timer ui-timer--warn' : 'ui-timer'}>
      <span className="ui-muted ui-small">{t('attempt.timeLeft')}</span>{' '}
      <strong role="timer" aria-label={t('attempt.timeLeft')}>
        {days > 0 && `${t('attempt.days', { n: days })} `}
        {text}
      </strong>
      {/* Голос только на порогах, а не каждую секунду. */}
      <output className="ui-visually-hidden">
        {ms > 0 && ms <= 60_000 ? t('attempt.timeLow1') : ms > 0 && warn ? t('attempt.timeLow5') : ''}
      </output>
    </div>
  )
}
