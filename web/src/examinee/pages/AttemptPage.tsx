import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useRef, useState } from 'react'
import { Link, Redirect, useLocation } from 'wouter'

import { api, isApiError, unwrap, type Attempt, type IssuedQuestion } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { clockFrom, type Clock } from '../attempt/clock'
import { Navigator } from '../attempt/Navigator'
import { QuestionBody } from '../attempt/QuestionBody'
import { Timer } from '../attempt/Timer'
import { Shell } from '../components/Shell'
import { Button, Card, ErrorBox } from '../components/ui'
import { useI18n } from '../i18n'

/** Прохождение: состояние попытки с сервера, дальше — Solver (FR-AT-3…7). */
export function AttemptPage({ id }: { id: number }) {
  const { t, tryT } = useI18n()
  const state = useQuery({
    queryKey: ['attempt', id],
    queryFn: () => unwrap(api.GET('/me/attempts/{attemptId}', { params: { path: { attemptId: id } } })),
    staleTime: Infinity,
    gcTime: 0,
    refetchOnWindowFocus: false,
    retry: false,
  })
  if (state.data?.status === 'finished') return <Redirect to={`/attempts/${id}/result`} replace />
  return (
    <Shell>
      {state.isPending && <p className="ui-muted">{t('common.loading')}</p>}
      {state.isError && (
        <>
          <ErrorBox>{errorText(state.error, tryT)}</ErrorBox>
          <Link href="/" className="ui-link">
            {t('home.back')}
          </Link>
        </>
      )}
      {state.data && <Solver key={id} attempt={state.data} />}
    </Shell>
  )
}

type Slot = {
  status: Attempt['questions'][number]['status']
  flagged: boolean
  selected: string[]
  content?: IssuedQuestion
  /** saving — запрос идёт, saved — сервер подтвердил, error — не сохранено. */
  save: 'idle' | 'saving' | 'saved' | 'error'
}

/** Сколько ждать после нуля на таймере, пока сервер сам закроет попытку (допуск 2 с, FR-AC-3). */
const EXPIRY_POLL_MS = 2500

function Solver({ attempt }: { attempt: Attempt }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  const id = attempt.id
  const total = attempt.questions.length

  // Отрисовывается slots; slotsRef — то же для обработчиков и ответов сервера, которые приходят позже.
  const [slots, setSlots] = useState<Record<number, Slot>>(() =>
    Object.fromEntries(attempt.questions.map((q) => [q.position, { status: q.status, flagged: q.flagged, selected: [], save: 'idle' } satisfies Slot])),
  )
  const slotsRef = useRef(slots)
  const patch = (position: number, p: Partial<Slot>) => {
    slotsRef.current = { ...slotsRef.current, [position]: { ...slotsRef.current[position]!, ...p } }
    setSlots(slotsRef.current)
  }

  const firstOpen = attempt.questions.find((q) => q.status !== 'answered')?.position ?? 1
  const [current, setCurrent] = useState(firstOpen)
  const [clock, setClock] = useState<Clock>(() => clockFrom(attempt))
  const [problem, setProblem] = useState<unknown>(null)
  const [confirming, setConfirming] = useState(false)
  const [finishing, setFinishing] = useState(false)

  // Номер запроса — монотонный в рамках попытки (FR-AC-5); запись идёт по очереди.
  const seq = useRef(attempt.last_seq)
  const latest = useRef<Record<number, number>>({})
  const chain = useRef<Promise<unknown>>(Promise.resolve())
  const enqueue = <T,>(task: () => Promise<T>): Promise<T> => {
    const run = chain.current.then(task)
    chain.current = run.catch(() => undefined)
    return run
  }
  const loading = useRef(new Set<number>())
  const path = (position: number) => ({ attemptId: id, position })

  const toResult = useCallback(() => {
    void qc.invalidateQueries({ queryKey: ['my', 'assignments'] })
    navigate(`/attempts/${id}/result`, { replace: true })
  }, [qc, navigate, id])

  /** Попытка закрыта сервером (время, отзыв): показываем результат. */
  const closedByServer = (err: unknown) => {
    if (!isApiError(err, 'attempt_finished')) return false
    toResult()
    return true
  }

  const show = async (position: number) => {
    setCurrent(position)
    setConfirming(false)
    setProblem(null)
    if (slotsRef.current[position]?.content || loading.current.has(position)) return
    loading.current.add(position)
    try {
      const r = await unwrap(api.POST('/me/attempts/{attemptId}/questions/{position}/issue', { params: { path: path(position) } }))
      setClock(clockFrom(r))
      patch(position, { content: r, status: r.status, flagged: r.flagged, selected: r.selected_keys })
    } catch (err) {
      if (!closedByServer(err)) setProblem(err)
    } finally {
      loading.current.delete(position)
    }
  }

  // Первый вопрос открывается сам; повтор эффекта в строгом режиме отсекает loading.
  const showRef = useRef(show)
  useEffect(() => {
    showRef.current = show
  })
  useEffect(() => {
    void showRef.current(firstOpen)
  }, [firstOpen])

  const choose = (position: number, keys: string[]) => {
    const mine = ++seq.current
    latest.current[position] = mine
    patch(position, { selected: keys, status: keys.length ? 'answered' : 'skipped', save: 'saving' })
    void enqueue(async () => {
      try {
        const r = await unwrap(
          api.PUT('/me/attempts/{attemptId}/questions/{position}/answer', { params: { path: path(position) }, body: { keys, seq: mine } }),
        )
        setClock(clockFrom(r))
        if (latest.current[position] === mine) patch(position, { save: 'saved' })
      } catch (err) {
        if (closedByServer(err)) return
        if (latest.current[position] === mine) patch(position, { save: 'error' })
      }
    })
  }

  const toggleFlag = (position: number) => {
    const flagged = !slotsRef.current[position]!.flagged
    patch(position, { flagged })
    void enqueue(async () => {
      try {
        const r = await unwrap(
          api.PUT('/me/attempts/{attemptId}/questions/{position}/flag', { params: { path: path(position) }, body: { flagged } }),
        )
        setClock(clockFrom(r))
      } catch (err) {
        if (closedByServer(err)) return
        patch(position, { flagged: !flagged })
        setProblem(err)
      }
    })
  }

  const unsaved = Object.values(slots).some((s) => s.save === 'error')

  const finish = async () => {
    setFinishing(true)
    setProblem(null)
    try {
      // После всех ещё не отправленных ответов (очередь).
      await enqueue(() => unwrap(api.POST('/me/attempts/{attemptId}/finish', { params: { path: { attemptId: id } } })))
      toResult()
    } catch (err) {
      setFinishing(false)
      if (!closedByServer(err)) setProblem(err)
    }
  }

  // Время вышло: попытку закрывает сервер, ждём это и показываем результат (FR-AT-6).
  const [timeUp, setTimeUp] = useState(false)
  const onExpired = useCallback(() => setTimeUp(true), [])
  useEffect(() => {
    if (!timeUp) return
    const ctl = new AbortController()
    const poll = async () => {
      while (!ctl.signal.aborted) {
        await new Promise((r) => setTimeout(r, EXPIRY_POLL_MS))
        if (ctl.signal.aborted) return
        try {
          const r = await unwrap(api.GET('/me/attempts/{attemptId}', { params: { path: { attemptId: id } } }))
          if (r.status === 'finished') return toResult()
          setClock(clockFrom(r))
        } catch {
          // связь пропала — пробуем снова
        }
      }
    }
    void poll()
    return () => ctl.abort()
  }, [timeUp, id, toResult])

  const slot = slots[current]!
  const marks = attempt.questions.map((q) => ({ position: q.position, status: slots[q.position]!.status, flagged: slots[q.position]!.flagged }))
  const imageUrl = (position: number) => (n: number) => `/api/v1/me/attempts/${id}/questions/${position}/images/${n}`
  const unanswered = marks.filter((m) => m.status !== 'answered').length
  const flagged = marks.filter((m) => m.flagged).length

  return (
    <Card>
      <div className="ui-attempt__bar">
        <h1>{t('attempt.title', { n: current, total })}</h1>
        <Timer clock={clock} onExpired={onExpired} />
      </div>
      {attempt.name && <p className="ui-muted ui-small" lang={attempt.lang}>{attempt.name}</p>}
      <Navigator marks={marks} current={current} onGo={(p) => void show(p)} />
      {timeUp && <p role="alert" className="ui-error">{t('attempt.timeUp')}</p>}
      {problem != null && <ErrorBox>{errorText(problem, tryT)}</ErrorBox>}
      {unsaved && (
        <ErrorBox>
          {t('attempt.saveFailed')}{' '}
          <button
            type="button"
            className="ui-button ui-button--link"
            onClick={() => {
              for (const [p, s] of Object.entries(slotsRef.current)) if (s.save === 'error') choose(Number(p), s.selected)
            }}
          >
            {t('attempt.retry')}
          </button>
        </ErrorBox>
      )}

      {confirming ? (
        <section className="ui-confirm" aria-labelledby="confirm-title">
          <h2 id="confirm-title">{t('attempt.confirmTitle')}</h2>
          <ul>
            <li>{t('attempt.unanswered', { n: unanswered })}</li>
            {flagged > 0 && <li>{t('attempt.flagged', { n: flagged })}</li>}
          </ul>
          <p className="ui-muted">{t('attempt.confirmNote')}</p>
          <div className="ui-actions">
            <Button variant="secondary" onClick={() => setConfirming(false)} disabled={finishing}>
              {t('attempt.confirmBack')}
            </Button>
            <Button onClick={() => void finish()} loading={finishing} disabled={unsaved}>
              {t('attempt.confirmFinish')}
            </Button>
          </div>
        </section>
      ) : (
        <>
          {slot.content ? (
            <QuestionBody
              key={current}
              q={slot.content}
              lang={attempt.lang}
              selected={slot.selected}
              imageUrl={imageUrl(current)}
              onChange={(keys) => choose(current, keys)}
            />
          ) : (
            !problem && <p className="ui-muted">{t('attempt.loadingQuestion')}</p>
          )}
          <p className="ui-muted ui-small ui-save" aria-live="polite">
            {slot.save === 'saving' && t('attempt.saving')}
            {slot.save === 'saved' && t('attempt.saved')}
          </p>
          <div className="ui-actions ui-actions--wrap">
            <Button variant="secondary" onClick={() => void show(current - 1)} disabled={current <= 1}>
              {t('attempt.prev')}
            </Button>
            <Button variant="secondary" onClick={() => void show(current + 1)} disabled={current >= total}>
              {t('attempt.next')}
            </Button>
            <Button variant="secondary" onClick={() => toggleFlag(current)} aria-pressed={slot.flagged} disabled={!slot.content}>
              {t(slot.flagged ? 'attempt.unflag' : 'attempt.flag')}
            </Button>
            <Button variant="secondary" onClick={() => choose(current, [])} disabled={slot.selected.length === 0}>
              {t('attempt.clear')}
            </Button>
          </div>
          <div className="ui-attempt__finish">
            <Button onClick={() => setConfirming(true)}>{t('attempt.finish')}</Button>
          </div>
        </>
      )}
    </Card>
  )
}
