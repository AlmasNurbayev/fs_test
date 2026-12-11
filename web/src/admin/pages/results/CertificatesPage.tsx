import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link as AriaLink, Cell, Column, Row, Table, TableBody, TableHeader } from 'react-aria-components'

import { api, unwrap } from '@shared/api'
import { FileIcon } from '@shared/FileIcon'
import { formatDate } from '@shared/format'
import { errorText } from '@shared/i18n/errors'

import { ClientPicker, type ClientChoice } from '../../components/ClientPicker'
import { useI18n } from '../../i18n'
import { Alert, Card, Tag } from '../../ui/Card'
import { SearchInput, Select } from '../../ui/inputs'
import { Pagination } from '../../ui/Pagination'
import { certificateHref, formatScore } from './resultUtils'

type Status = 'valid' | 'revoked'

/**
 * Реестр сертификатов (FR-RE-6, решение 130): поиск по номеру, ФИО и логину, отбор по клиенту
 * и состоянию. Недействительный (попытка аннулирована) — серой строкой с меткой; скачать
 * можно и его — в PDF он помечен.
 */
export default function CertificatesPage() {
  const { t, tryT } = useI18n()
  const [client, setClient] = useState<ClientChoice>('all')
  const [q, setQ] = useState('')
  const [status, setStatus] = useState<Status | undefined>()
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const query = {
    client_id: client === 'all' ? undefined : client,
    q: q || undefined,
    status,
    limit: pageSize,
    offset: (page - 1) * pageSize,
  }
  const list = useQuery({
    queryKey: ['certificates', query],
    queryFn: () => unwrap(api.GET('/certificates', { params: { query } })),
    placeholderData: keepPreviousData,
  })
  const items = list.data?.items ?? []
  const apply = (fn: () => void) => {
    fn()
    setPage(1)
  }
  return (
    <Card title={t('certificates.title', { total: list.data?.total ?? 0 })}>
      <div className="fs-filters">
        <ClientPicker value={client} onChange={(v) => apply(() => setClient(v))} allowAll />
        <SearchInput label={t('certificates.search')} defaultValue="" onSubmit={(v) => apply(() => setQ(v))} />
        <Select<Status>
          label={t('certificates.status')}
          allLabel={t('common.all')}
          value={status}
          onChange={(v) => apply(() => setStatus(v))}
          options={[
            { value: 'valid', label: t('certificates.valid') },
            { value: 'revoked', label: t('certificates.revoked') },
          ]}
        />
      </div>
      {list.isError && <Alert tone="error" title={errorText(list.error, tryT)} />}
      <div className="ui-table-wrap">
        <Table aria-label={t('nav.certificates')} className="ui-table" data-busy={list.isFetching || undefined}>
          <TableHeader>
            <Column id="number" isRowHeader>
              {t('certificates.col.number')}
            </Column>
            <Column id="person">{t('results.col.person')}</Column>
            <Column id="test">{t('results.col.test')}</Column>
            <Column id="result">{t('results.col.result')}</Column>
            <Column id="issued">{t('certificates.col.issued')}</Column>
            <Column id="file">{t('certificates.col.file')}</Column>
          </TableHeader>
          <TableBody
            items={items}
            renderEmptyState={() => <div className="ui-table__empty">{list.isPending ? t('common.loading') : t('certificates.empty')}</div>}
          >
            {(c) => (
              <Row id={c.id} className={c.revoked_at ? 'fs-annulled' : undefined}>
                <Cell>
                  {c.number}
                  {c.revoked_at && (
                    <div>
                      <Tag tone="error">{t('certificates.revokedAt', { at: formatDate(c.revoked_at) })}</Tag>
                    </div>
                  )}
                </Cell>
                <Cell>
                  <AriaLink href={`/results/${c.attempt.id}`} className="ui-link">
                    {c.attempt.full_name}
                  </AriaLink>
                  <div className="ui-muted">{c.attempt.login}</div>
                </Cell>
                <Cell>
                  {c.attempt.test_name ?? c.attempt.test_name_kk}
                  <div className="ui-muted">{[c.attempt.client_name, c.attempt.project_name].join(' · ')}</div>
                </Cell>
                <Cell>
                  {t('results.score', {
                    score: formatScore(c.attempt.score),
                    max: formatScore(c.attempt.max_score),
                    percent: formatScore(c.attempt.percent),
                  })}
                </Cell>
                <Cell>{formatDate(c.issued_at)}</Cell>
                <Cell>
                  <a
                    className="ui-button ui-button--secondary fs-file-button"
                    href={certificateHref(c.id)}
                    download
                    aria-label={t('certificates.download', { number: c.number })}
                    title={t('certificates.download', { number: c.number })}
                  >
                    <FileIcon kind="pdf" />
                  </a>
                </Cell>
              </Row>
            )}
          </TableBody>
        </Table>
      </div>
      <Pagination
        page={page}
        pageSize={pageSize}
        total={list.data?.total ?? 0}
        onChange={setPage}
        onPageSizeChange={(n) => {
          setPageSize(n)
          setPage(1)
        }}
      />
    </Card>
  )
}
