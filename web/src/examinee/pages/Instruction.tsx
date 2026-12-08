import { useId, useState } from 'react'

import type { Lang, Me, MyAssignment } from '@shared/api'
import { formatInZone } from '@shared/format'

import { Button, Card } from '../components/ui'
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
      <State state={a.state} />
    </Card>
  )
}

/** Что можно сделать сейчас. Старт попытки появится в частях 4.2 и 4.3. */
function State({ state }: { state: MyAssignment['state'] }) {
  const { t } = useI18n()
  if (state === 'expired') return <p>{t('assignment.expired')}</p>
  if (state === 'finished') return <p>{t('assignment.done')}</p>
  return (
    <>
      <Button disabled>{t('instruction.start')}</Button>
      <p className="ui-muted ui-small">{t(state === 'upcoming' ? 'instruction.notOpen' : 'instruction.soon')}</p>
    </>
  )
}
