import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useLocation } from 'wouter'

import { api, unwrap, type Lang, type Me, type MyAssignment } from '@shared/api'
import { formatInZone } from '@shared/format'
import { errorText } from '@shared/i18n/errors'

import { ResultLine } from '../components/ResultLine'
import { Button, Card, ErrorBox } from '../components/ui'
import { useI18n } from '../i18n'
import { attemptsLeft, localized } from '../myAssignments'

/** Экран перед стартом (FR-AT-2) с выбором языка тестирования (FR-LANG-6). */
export function Instruction({ me, item: a }: { me: Me; item: MyAssignment }) {
  const { t, lang } = useI18n()
  const name = useId()
  const [chosen, setChosen] = useState<Lang | undefined>(undefined)
  // По умолчанию — язык из профиля, если тестирование на нём проходят.
  const testLang = chosen ?? (a.languages.includes(me.preferred_lang) ? me.preferred_lang : (a.languages[0] ?? 'ru'))
  const instruction = localized(a.description, a.description_kk, testLang)
  const facts: [string, string][] = [
    [t('instruction.questions'), String(a.question_count)],
    [t('instruction.time'), a.time_limit_sec ? t('instruction.minutes', { n: Math.ceil(a.time_limit_sec / 60) }) : t('instruction.noLimit')],
    [t('instruction.pass'), t(a.pass_mode === 'percent' ? 'instruction.percent' : 'instruction.points', { n: a.pass_score })],
    [t('assignment.attemptsLeft'), t('assignment.attemptsOf', { left: attemptsLeft(a), total: a.attempts_total })],
    [t('assignment.deadline'), `${formatInZone(a.ends_at, a.time_zone, lang)} (${a.time_zone})`],
  ]
  if (a.state === 'upcoming' && a.starts_at) facts.push([t('assignment.opens'), formatInZone(a.starts_at, a.time_zone, lang)])
  if (a.languages.length === 1) facts.push([t('instruction.language'), t(`instruction.${testLang}`)])

  return (
    <Card>
      <h1 lang={testLang}>{localized(a.name, a.name_kk, testLang)}</h1>
      {instruction && (
        <>
          <h2>{t('instruction.title')}</h2>
          <p className="ui-text" lang={testLang}>
            {instruction}
          </p>
        </>
      )}
      <dl className="ui-facts">
        {facts.map(([term, value]) => (
          <div key={term}>
            <dt>{term}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
      {a.languages.length > 1 && (
        <fieldset className="ui-choice">
          <legend>{t('instruction.language')}</legend>
          {a.languages.map((l) => (
            <label key={l}>
              <input type="radio" name={name} value={l} checked={testLang === l} onChange={() => setChosen(l)} />
              <span lang={l}>{t(`instruction.${l}`)}</span>
            </label>
          ))}
          <p className="ui-muted ui-small">{t('instruction.languageOnce')}</p>
        </fieldset>
      )}
      <State item={a} lang={testLang} />
    </Card>
  )
}

/** Что можно сделать сейчас: начать, продолжить идущую попытку или посмотреть результат. */
function State({ item: a, lang }: { item: MyAssignment; lang: Lang }) {
  const { t, tryT } = useI18n()
  const qc = useQueryClient()
  const [, navigate] = useLocation()
  // Идущая попытка возвращается тем же запросом, язык у неё уже выбран (FR-AC-7).
  const start = useMutation({
    mutationFn: () => unwrap(api.POST('/me/assignments/{assignmentId}/attempts', { params: { path: { assignmentId: a.id } }, body: { lang } })),
    onSuccess: (attempt) => {
      void qc.invalidateQueries({ queryKey: ['my', 'assignments'] })
      navigate(`/attempts/${attempt.id}`)
    },
  })
  // Итог последней попытки сразу на карточке (решение 120), ссылка — только на разбор.
  const previous = <ResultLine item={a} />
  if (a.state === 'expired') {
    return (
      <>
        <p>{t('assignment.expired')}</p>
        {previous}
      </>
    )
  }
  if (a.state === 'finished') {
    return (
      <>
        <p>{t('assignment.done')}</p>
        {previous}
      </>
    )
  }
  return (
    <>
      {start.isError && <ErrorBox>{errorText(start.error, tryT)}</ErrorBox>}
      <Button onClick={() => start.mutate()} loading={start.isPending} disabled={a.state === 'upcoming'}>
        {t(a.state === 'in_progress' ? 'instruction.continue' : 'instruction.start')}
      </Button>
      {a.state === 'upcoming' && <p className="ui-muted ui-small">{t('instruction.notOpen')}</p>}
      {previous}
    </>
  )
}
