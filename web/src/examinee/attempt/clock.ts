import { useEffect, useState } from 'react'

/** Часы сервера: клиент только показывает deadline_at − server_now (FR-AC-3). */
export interface Clock {
  deadline: string
  /** Насколько часы сервера впереди часов браузера, мс. */
  offset: number
}

export function clockFrom(r: { deadline_at: string; server_now: string }): Clock {
  return { deadline: r.deadline_at, offset: Date.parse(r.server_now) - Date.now() }
}

/** Сколько осталось, мс; пересчитывается каждую секунду, ошибка отображения — не больше секунды. */
export function useRemaining(clock: Clock): number {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(id)
  }, [])
  return Date.parse(clock.deadline) - (now + clock.offset)
}

const pad = (n: number) => String(n).padStart(2, '0')

/** «МИН:СЕК», с часами — «Ч:МИН:СЕК»; сутки и больше — число суток отдельно. */
export function formatRemaining(ms: number): { days: number; clock: string } {
  const total = Math.max(0, Math.ceil(ms / 1000))
  const days = Math.floor(total / 86400)
  const h = Math.floor((total % 86400) / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  return { days, clock: days > 0 || h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}` }
}
