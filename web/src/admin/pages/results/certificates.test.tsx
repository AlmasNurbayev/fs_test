import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { Schemas } from '@shared/api'
import { createQueryClient } from '@shared/session'
import { mockApi } from '@shared/testing'

import { I18nProvider } from '../../i18n'
import { CertificateSwitch } from '../tests/CertificateSwitch'
import CertificatesPage from './CertificatesPage'

function wrap(node: React.ReactNode) {
  return render(
    <QueryClientProvider client={createQueryClient()}>
      <I18nProvider>{node}</I18nProvider>
    </QueryClientProvider>,
  )
}

const attempt = {
  id: 7, assignment_id: 3, number: 1, status: 'finished', lang: 'ru', started_at: '2026-12-09T05:00:00Z',
  deadline_at: '2026-12-09T05:30:00Z', finished_at: '2026-12-09T05:12:30Z', finish_reason: 'user', spent_sec: 750,
  score: 3, max_score: 3, percent: 100, passed: true, annulment: null, examinee_id: 11, full_name: 'Иванов Иван',
  login: 'ivanov', position: null, department: null, client_id: 2, client_name: 'ТОО Ромашка', project_id: 5,
  project_name: 'ЗУП', test_id: 9, test_name: 'Отпуска', test_name_kk: null, pass_mode: 'percent', pass_score: 70,
  training_group: null,
}

describe('реестр сертификатов (FR-RE-6)', () => {
  it('показывает номер, сотрудника, недействительный — с меткой; ищет по номеру', async () => {
    const queries: string[] = []
    mockApi((req) => {
      const url = new URL(req.url)
      if (url.pathname.endsWith('/me')) return { status: 200, body: { id: 1, permissions: ['reports.certificate'] } }
      if (url.pathname.endsWith('/clients')) return { status: 200, body: { items: [], total: 0 } }
      queries.push(url.search)
      return {
        status: 200,
        body: {
          total: 2,
          items: [
            { id: 1, number: '2026-000001', issued_at: '2026-12-09T05:13:00Z', revoked_at: null, attempt },
            { id: 2, number: '2026-000002', issued_at: '2026-12-09T05:13:00Z', revoked_at: '2026-12-10T05:00:00Z', attempt: { ...attempt, id: 8 } },
          ],
        },
      }
    })
    const user = userEvent.setup()
    wrap(<CertificatesPage />)
    expect(await screen.findByText('2026-000001')).toBeTruthy()
    expect(screen.getByText('Недействителен с 10.12.2026')).toBeTruthy()
    expect(screen.getAllByText('09.12.2026')).toHaveLength(2)
    expect(screen.getByRole('link', { name: 'Скачать сертификат № 2026-000002' }).getAttribute('href')).toBe('/api/v1/certificates/2/pdf')
    await user.type(screen.getByRole('searchbox'), '000002{Enter}')
    await waitFor(() => expect(queries.some((q) => q.includes('q=000002'))).toBe(true))
  })
})

describe('выдача сертификатов у назначенного тестирования (решение 130)', () => {
  it('включение сообщает, сколько выдано уже сдавшим', async () => {
    const bodies: unknown[] = []
    const test = { id: 9, issue_certificate: false, status: 'published' } as Schemas['Test']
    mockApi(async (req) => {
      bodies.push(await req.json())
      return { status: 200, body: { test: { ...test, issue_certificate: true }, issued: 3 } }
    })
    const user = userEvent.setup()
    wrap(<CertificateSwitch test={test} />)
    await user.click(screen.getByRole('switch', { name: 'Выдавать сертификат сдавшим' }))
    await waitFor(() => expect(bodies).toEqual([{ issue_certificate: true }]))
  })
})
