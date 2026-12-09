import { useQuery } from '@tanstack/react-query'
import { Link, useLocation, useSearch } from 'wouter'

import { api, unwrap } from '@shared/api'
import { errorText } from '@shared/i18n/errors'

import { useI18n } from '../../../i18n'
import { Loading } from '../../../ui/Button'
import { Alert, Card, Result, Tag } from '../../../ui/Card'
import { Tabs } from '../../../ui/Tabs'
import { ImportForm } from './ImportForm'
import { ImportJournal } from './ImportJournal'
import { ImportPreviewView } from './ImportPreview'

/**
 * Импорт вопросов из Excel (FR-IMP-1…7): шаг 1 — форма, шаг 2 — предпросмотр `?import=ID`
 * (так его можно открыть из журнала), ниже — журнал.
 */
export default function ImportPage() {
  const { t } = useI18n()
  const [, navigate] = useLocation()
  const params = new URLSearchParams(useSearch())
  const param = params.get('import')
  const importId = param && /^\d+$/.test(param) ? Number(param) : null
  const tab = params.get('tab') === 'journal' ? 'journal' : 'upload'

  return (
    <Card
      title={t('import.title')}
      extra={
        <Link href="/questions" className="ui-link">
          {t('import.toQuestions')}
        </Link>
      }
    >
      {importId === null ? (
        <Tabs
          label={t('import.tabs')}
          selectedId={tab}
          onSelect={(id) => navigate(id === 'journal' ? '/questions/import?tab=journal' : '/questions/import', { replace: true })}
          items={[
            { id: 'upload', title: t('import.tabUpload'), content: <ImportForm onUploaded={(id) => navigate(`/questions/import?import=${id}`)} /> },
            { id: 'journal', title: t('import.journal'), content: <ImportJournal /> },
          ]}
        />
      ) : (
        <Step2
          id={importId}
          // После загрузки открывается журнал: в нём виден итог; после отмены — снова форма.
          onDone={(committed) => navigate(committed ? '/questions/import?tab=journal' : '/questions/import', { replace: true })}
        />
      )}
    </Card>
  )
}

function Step2({ id, onDone }: { id: number; onDone: (committed: boolean) => void }) {
  const { t, tryT } = useI18n()
  const q = useQuery({
    queryKey: ['imports', id],
    queryFn: () => unwrap(api.GET('/imports/{importId}', { params: { path: { importId: id } } })),
  })
  if (q.isPending) return <Loading label={t('common.loading')} />
  if (q.isError) {
    return <Result title={errorText(q.error, tryT)} actions={<Link href="/questions/import" className="ui-link">{t('import.back')}</Link>} />
  }
  const imp = q.data
  if (imp.status !== 'preview') {
    return (
      <Alert tone={imp.status === 'committed' ? 'success' : 'info'} title={t(`import.status.${imp.status}`)}>
        {imp.status === 'committed' && t('import.resultCounts', { created: imp.created_count, updated: imp.updated_count, skipped: imp.skipped_count })}{' '}
        <Tag>{imp.file_name}</Tag> <Link href="/questions/import" className="ui-link">{t('import.back')}</Link>
      </Alert>
    )
  }
  return <ImportPreviewView preview={imp} onDone={onDone} />
}
