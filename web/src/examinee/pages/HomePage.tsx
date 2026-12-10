import { Link } from 'wouter'

import type { Me, MyAssignment } from '@shared/api'
import { formatInZone } from '@shared/format'
import { errorText } from '@shared/i18n/errors'

import { Shell } from '../components/Shell'
import { Card, ErrorBox } from '../components/ui'
import { useI18n } from '../i18n'
import { attemptsLeft, localized, useMyAssignments } from '../myAssignments'
import { Instruction } from './Instruction'

/** «Мои тестирования»: в процессе, доступные, завершённые (FR-AT-1). */
export function HomePage({ me }: { me: Me }) {
  const { t, tryT } = useI18n()
  const list = useMyAssignments()
  const items = list.data ?? []

  // По ссылке тестирование одно — сразу его инструкция (FR-AS-4).
  const single = me.via_link && items.length === 1 ? items[0] : undefined
  if (single) {
    return (
      <Shell>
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
      <h1>{t('home.title')}</h1>
      <p>{t('home.greeting', { name: me.full_name })}</p>
      {/* Свои результаты (FR-RP-4); по ссылке тестирование одно — у него своя страница результата. */}
      {!me.via_link && (
        <p>
          <Link href="/results" className="ui-link">
            {t('home.results')}
          </Link>
        </p>
      )}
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

function Item({ item: a }: { item: MyAssignment }) {
  const { t, lang } = useI18n()
  const over = a.state === 'finished' || a.state === 'expired'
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
        </div>
        {!over && (
          <Link href={`/assignments/${a.id}`} className="ui-button ui-button--secondary">
            {t(a.state === 'in_progress' ? 'instruction.continue' : 'home.open')}
          </Link>
        )}
        {over && a.attempt_id != null && (
          <Link href={`/attempts/${a.attempt_id}/result`} className="ui-button ui-button--secondary">
            {t('instruction.result')}
          </Link>
        )}
      </div>
    </Card>
  )
}
