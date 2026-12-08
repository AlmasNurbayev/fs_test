import { Link } from 'wouter'

import type { Me } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { Shell } from '../components/Shell'
import { ErrorBox } from '../components/ui'
import { useI18n } from '../i18n'
import { useMyAssignments } from '../myAssignments'
import { Instruction } from './Instruction'

/** Инструкция одного из своих назначений; чужое сервер не отдаёт, и его здесь «нет». */
export function AssignmentPage({ me, id }: { me: Me; id: number }) {
  const { t, tryT } = useI18n()
  const list = useMyAssignments()
  const item = list.data?.find((a) => a.id === id)
  return (
    <Shell>
      <p>
        <Link href="/" className="ui-link">
          {t('home.back')}
        </Link>
      </p>
      {list.isPending && <p className="ui-muted">{t('common.loading')}</p>}
      {list.isError && <ErrorBox>{errorText(list.error, tryT)}</ErrorBox>}
      {list.isSuccess && !item && <ErrorBox>{t('instruction.missing')}</ErrorBox>}
      {item && <Instruction key={item.id} me={me} item={item} />}
    </Shell>
  )
}
