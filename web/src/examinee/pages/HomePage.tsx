import { Link } from 'wouter'

import type { Me, MyAssignment } from '@shared/api'
import { formatInZone } from '@shared/format'
import { errorText } from '@shared/i18n/errors'

import { Shell } from '../components/Shell'
import { ResultLine } from '../components/ResultLine'
import { Card, ErrorBox } from '../components/ui'
import { useI18n } from '../i18n'
import { attemptsLeft, localized, useMyAssignments } from '../myAssignments'
import { useMyProfile } from '../myProfile'
import { Instruction } from './Instruction'

/**
 * Начальная страница: профиль тестируемого (ФИО, организация, должность, подразделение), ниже —
 * «Мои тестирования»: в процессе, доступные, завершённые (FR-AT-1). По ссылке под профилем сразу
 * инструкция её назначения (FR-AS-4).
 */
export function HomePage({ me }: { me: Me }) {
  const { t, tryT } = useI18n()
  const list = useMyAssignments()
  const items = list.data ?? []

  // По ссылке тестирование одно — сразу его инструкция (FR-AS-4).
  const single = me.via_link && items.length === 1 ? items[0] : undefined
  if (single) {
    return (
      <Shell>
        <Profile me={me} />
        <Welcome single active={!isOver(single)} />
        <Instruction me={me} item={single} />
      </Shell>
    )
  }

  // Сервер отдаёт по убыванию срока; незавершённые удобнее по ближайшему.
  const soonest = [...items].reverse()
  const groups = [
    { key: 'home.inProgress', items: soonest.filter((a) => a.state === 'in_progress') },
    { key: 'home.available', items: soonest.filter((a) => a.state === 'available' || a.state === 'upcoming') },
    { key: 'home.finished', items: items.filter((a) => a.state === 'finished' || a.state === 'expired') },
  ] as const

  return (
    <Shell>
      <Profile me={me} />
      {/* Приветствие и правила — пока есть что проходить; при пустом или завершённом списке они лишние. */}
      <Welcome active={items.some((a) => !isOver(a))} />
      <div className="ui-section-head">
        <h1>{t('home.title')}</h1>
        {/* Свои результаты (FR-RP-4); по ссылке тестирование одно — у него своя страница результата. */}
        {!me.via_link && (
          <Link href="/results" className="ui-link">
            {t('home.results')}
          </Link>
        )}
      </div>
      {list.isPending && <p className="ui-muted">{t('common.loading')}</p>}
      {list.isError && <ErrorBox>{errorText(list.error, tryT)}</ErrorBox>}
      {list.isSuccess && items.length === 0 && <p className="ui-muted">{t('home.empty')}</p>}
      {groups.map(
        (g) =>
          g.items.length > 0 && (
            <section key={g.key}>
              <h2>{t(g.key)}</h2>
              {g.items.map((a) => (
                <Item key={a.id} item={a} />
              ))}
            </section>
          ),
      )}
    </Shell>
  )
}

/**
 * Кто проходит тестирование: ФИО, организация (клиент), должность и подразделение — чтобы на общем
 * компьютере учебного класса было видно, под чьей записью идёт вход. Пока профиль грузится или не
 * загрузился, видно ФИО из сессии: ошибка профиля не мешает проходить тестирование.
 */
function Profile({ me }: { me: Me }) {
  const { t } = useI18n()
  const profile = useMyProfile().data
  const name = profile?.full_name ?? me.full_name
  const facts = [
    { key: 'profile.client', value: profile?.client_name },
    { key: 'profile.position', value: profile?.position },
    { key: 'profile.department', value: profile?.department },
  ] as const
  return (
    <section className="ui-profile" aria-label={t('profile.title')}>
      {/* Значок человека, а не инициалы: «I I» у коротких ФИО читались как «пауза». */}
      <svg className="ui-profile__avatar" viewBox="0 0 24 24" aria-hidden="true">
        <circle cx="12" cy="8.5" r="4" />
        <path d="M4 20.5c0-4.1 3.6-7 8-7s8 2.9 8 7z" />
      </svg>
      <div className="ui-profile__body">
        <p className="ui-profile__name">{name}</p>
        <dl className="ui-profile__facts">
          {facts.map(
            (f) =>
              f.value && (
                <div key={f.key}>
                  <dt>{t(f.key)}</dt>
                  <dd>{f.value}</dd>
                </div>
              ),
          )}
        </dl>
      </div>
    </section>
  )
}

const isOver = (a: MyAssignment) => a.state === 'finished' || a.state === 'expired'

/**
 * Приветствие и общие правила прохождения перед тестированиями (решение 131): в какой системе
 * тестируемый, что нажать и как идёт время. Название организатора — из его реквизитов; пока профиль
 * не загрузился или название не задано — без него. Правила свёрнуты, чтобы назначения были видны
 * без прокрутки. single — вход по ссылке: тестирование одно,
 * его параметры ниже. active — есть что проходить; иначе только приветствие, без «нажмите…».
 */
function Welcome({ single, active }: { single?: boolean; active: boolean }) {
  const { t } = useI18n()
  const org = useMyProfile().data?.organizer_name
  const buttons = {
    open: t('home.open'), start: t('instruction.start'), next: t('attempt.next'), prev: t('attempt.prev'),
    flag: t('attempt.flag'), finish: t('attempt.finish'), logout: t('nav.logout'),
  }
  const rules = ['rules.calm', 'rules.1', 'rules.2', 'rules.3', 'rules.4', 'rules.5', 'rules.6', 'rules.7', 'rules.8'] as const
  return (
    <section className="ui-card ui-welcome" aria-labelledby="welcome-title">
      <h2 id="welcome-title">{t('welcome.title')}</h2>
      <p>
        {org ? t('welcome.intro', { org }) : t('welcome.introNoOrg')}
        {active && <> {t(single ? 'welcome.single' : 'welcome.list', buttons)}</>}
      </p>
      {active && (
        // Свёрнуты, чтобы тестирования были видны без прокрутки; раскрываются по щелчку.
        <details className="ui-rules">
          <summary>{t('rules.title')}</summary>
          <ul>
            {rules.map((k) => (
              <li key={k}>{t(k, buttons)}</li>
            ))}
          </ul>
        </details>
      )}
    </section>
  )
}

function Item({ item: a }: { item: MyAssignment }) {
  const { t, lang } = useI18n()
  const over = isOver(a)
  return (
    <Card>
      <div className="ui-card__head">
        <div>
          <h3>{localized(a.name, a.name_kk, lang)}</h3>
          <p className="ui-muted ui-small">
            {a.state === 'upcoming' && a.starts_at && (
              <>
                {t('assignment.opens')}: {formatInZone(a.starts_at, a.time_zone, lang)}
                <br />
              </>
            )}
            {t('assignment.deadline')}: {formatInZone(a.ends_at, a.time_zone, lang)} ({a.time_zone})
            <br />
            {over
              ? t(a.state === 'expired' ? 'assignment.expired' : 'assignment.done')
              : `${t('assignment.attemptsLeft')}: ${t('assignment.attemptsOf', { left: attemptsLeft(a), total: a.attempts_total })}`}
          </p>
          {/* Итог последней попытки сразу в списке (решение 120). */}
          <ResultLine item={a} />
        </div>
        {!over && (
          <Link href={`/assignments/${a.id}`} className="ui-button ui-button--secondary">
            {t(a.state === 'in_progress' ? 'instruction.continue' : 'home.open')}
          </Link>
        )}
      </div>
    </Card>
  )
}
